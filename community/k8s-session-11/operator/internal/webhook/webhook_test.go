package webhook

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	admissionapi "k8s.io/api/admission/v1"
	admissionv1 "k8s.io/api/admissionregistration/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	v1alpha1 "gdgchapelhill.dev/weather-operator/api/v1alpha1"
)

func newClient(t *testing.T, objs ...client.Object) client.Client {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := v1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	return fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).Build()
}

func report(name, temperature string) *v1alpha1.WeatherReport {
	return &v1alpha1.WeatherReport{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Spec:       v1alpha1.WeatherReportSpec{City: "Chapel Hill"},
		Status:     v1alpha1.WeatherReportStatus{Temperature: temperature, Weather: "clear sky"},
	}
}

func TestHandle(t *testing.T) {
	i := &Injector{Client: newClient(t, report("chapel-hill", "20.0 C (68.0 F)"), report("new", ""))}
	for name, tc := range map[string]struct {
		label, namespace  string
		env               []corev1.EnvVar
		patches, warnings int
	}{
		"no label":        {"", "default", nil, 0, 0},
		"injects":         {"chapel-hill", "default", nil, 1, 0},                                                 // one patch: the env list
		"keeps own value": {"chapel-hill", "default", []corev1.EnvVar{{Name: "WEATHER_CITY", Value: "x"}}, 2, 0}, // two patches: two items
		"no such report":  {"nope", "default", nil, 0, 1},
		"not ready":       {"new", "default", nil, 0, 1},
		"other namespace": {"chapel-hill", "other", nil, 0, 1},
	} {
		pod := corev1.Pod{Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "c", Env: tc.env}}}}
		if tc.label != "" {
			pod.Labels = map[string]string{Label: tc.label}
		}
		raw, _ := json.Marshal(pod)
		resp := i.Handle(context.Background(), admission.Request{AdmissionRequest: admissionapi.AdmissionRequest{
			Namespace: tc.namespace, Object: runtime.RawExtension{Raw: raw}}})
		if !resp.Allowed || len(resp.Patches) != tc.patches || len(resp.Warnings) != tc.warnings {
			t.Errorf("%s: allowed=%v patches=%v warnings=%v", name, resp.Allowed, resp.Patches, resp.Warnings)
		}
	}
}

func TestInjectKeepsOwnValue(t *testing.T) {
	pod := corev1.Pod{Spec: corev1.PodSpec{Containers: []corev1.Container{
		{Env: []corev1.EnvVar{{Name: "WEATHER_CITY", Value: "mine"}}}, {}}}}
	inject(&pod, report("r", "20.0 C (68.0 F)"))
	first, second := pod.Spec.Containers[0].Env, pod.Spec.Containers[1].Env
	if len(first) != 3 || first[0].Value != "mine" || len(second) != 3 || second[0].Value != "Chapel Hill" {
		t.Errorf("first = %v, second = %v", first, second)
	}
}

func TestBadRequestIsRefused(t *testing.T) {
	resp := (&Injector{}).Handle(context.Background(), admission.Request{AdmissionRequest: admissionapi.AdmissionRequest{
		Object: runtime.RawExtension{Raw: []byte("not json")}}})
	if resp.Allowed {
		t.Error("allowed a request it could not read")
	}
}

// A client that trusts only the published text must be able to connect, like the API server does.
func TestCertificateIsTrusted(t *testing.T) {
	const name = "weather-operator-webhook.weather-system.svc"
	cert, public, err := NewCertificate(name)
	if err != nil {
		t.Fatal(err)
	}
	s := httptest.NewUnstartedServer(http.NotFoundHandler())
	s.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	s.StartTLS()
	defer s.Close()
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(public)
	conn, err := tls.Dial("tcp", s.Listener.Addr().String(), &tls.Config{RootCAs: roots, ServerName: name})
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.Close()
}

func TestPublisher(t *testing.T) {
	ctx := context.Background()
	c := newClient(t, &admissionv1.MutatingWebhookConfiguration{
		ObjectMeta: metav1.ObjectMeta{Name: "w"}, Webhooks: []admissionv1.MutatingWebhook{{Name: "a.b.c"}}})
	p := &CertificatePublisher{Reader: c, Writer: c, ConfigName: "w", Public: []byte("pem")}
	if p.Ready(nil) == nil {
		t.Error("ready before publishing")
	}
	if changed, err := p.sync(ctx); !changed || err != nil {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	var got admissionv1.MutatingWebhookConfiguration
	if err := c.Get(ctx, client.ObjectKey{Name: "w"}, &got); err != nil || string(got.Webhooks[0].ClientConfig.CABundle) != "pem" {
		t.Fatalf("%v %v", got.Webhooks, err)
	}
	if changed, _ := p.sync(ctx); changed {
		t.Error("second sync should change nothing")
	}
	p.ConfigName = "missing"
	if _, err := p.sync(ctx); err == nil {
		t.Error("want an error when the configuration is missing")
	}
}
