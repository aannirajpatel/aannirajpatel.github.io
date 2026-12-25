// The weather operator: one program that watches WeatherReports and acts on them.
package main

import (
	"crypto/tls"
	"flag"
	"os"
	"time"

	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
	"sigs.k8s.io/controller-runtime/pkg/webhook"

	v1alpha1 "gdgchapelhill.dev/weather-operator/api/v1alpha1"
	"gdgchapelhill.dev/weather-operator/internal/controller"
	"gdgchapelhill.dev/weather-operator/internal/weather"
	weatherwebhook "gdgchapelhill.dev/weather-operator/internal/webhook"
)

// Both names must match the YAML in config/webhook.
const (
	webhookDNSName    = "weather-operator-webhook.weather-system.svc"
	webhookConfigName = "weather-injector"
)

func main() {
	refresh := flag.Duration("refresh", 10*time.Minute, "how old the weather may get")
	flag.Parse()
	ctrl.SetLogger(zap.New(zap.UseDevMode(true)))
	log := ctrl.Log.WithName("setup")

	// The scheme lists the object types this program understands.
	scheme := runtime.NewScheme()
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(v1alpha1.AddToScheme(scheme))

	// NEW in Session 11: our HTTPS certificate, made fresh at every start.
	cert, publicCert, err := weatherwebhook.NewCertificate(webhookDNSName)
	exitOn(err, "make a certificate")

	// The manager connects to the API server, keeps a local copy of what we watch, and runs our loop.
	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), ctrl.Options{
		Scheme:                 scheme,
		HealthProbeBindAddress: ":8081",
		Metrics:                metricsserver.Options{BindAddress: "0"}, // off, to keep the lab small
		WebhookServer: webhook.NewServer(webhook.Options{Port: 9443, TLSOpts: []func(*tls.Config){
			func(c *tls.Config) {
				c.GetCertificate = func(*tls.ClientHelloInfo) (*tls.Certificate, error) { return &cert, nil }
			},
		}}),
	})
	exitOn(err, "create manager")

	provider := weather.New(os.Getenv("API_KEY"))
	log.Info("weather provider", "name", provider.Name())
	exitOn((&controller.WeatherReportReconciler{
		Client:  mgr.GetClient(),
		Weather: provider,
		Refresh: *refresh,

		BoardNamespace: os.Getenv("POD_NAMESPACE"),
	}).SetupWithManager(mgr), "set up controller")

	// NEW in Session 11: answer the API server on /mutate-pods, and tell it which certificate to trust.
	mgr.GetWebhookServer().Register("/mutate-pods", &webhook.Admission{
		Handler: &weatherwebhook.Injector{Client: mgr.GetClient()},
	})
	publisher := &weatherwebhook.CertificatePublisher{
		Reader: mgr.GetAPIReader(), Writer: mgr.GetClient(), ConfigName: webhookConfigName, Public: publicCert,
	}
	exitOn(mgr.Add(publisher), "add certificate publisher")
	exitOn(mgr.AddReadyzCheck("certificate", publisher.Ready), "add certificate check")
	exitOn(mgr.AddReadyzCheck("webhook", mgr.GetWebhookServer().StartedChecker()), "add webhook check")

	exitOn(mgr.AddHealthzCheck("ping", healthz.Ping), "add health check")
	exitOn(mgr.Start(ctrl.SetupSignalHandler()), "run")
}

func exitOn(err error, doing string) {
	if err != nil {
		ctrl.Log.Error(err, "could not "+doing)
		os.Exit(1)
	}
}
