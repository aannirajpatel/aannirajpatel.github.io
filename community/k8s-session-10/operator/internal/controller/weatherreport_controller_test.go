package controller

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	v1alpha1 "gdgchapelhill.dev/weather-operator/api/v1alpha1"
	"gdgchapelhill.dev/weather-operator/internal/weather"
)

type fakeWeather struct {
	calls int
	err   error
}

func (f *fakeWeather) Name() string { return "Fake" }
func (f *fakeWeather) Current(context.Context, string) (weather.Current, error) {
	f.calls++
	return weather.Current{Celsius: 20, Description: "clear sky"}, f.err
}

var key = client.ObjectKey{Namespace: "default", Name: "chapel-hill"}

func newReport() *v1alpha1.WeatherReport {
	return &v1alpha1.WeatherReport{
		ObjectMeta: metav1.ObjectMeta{Name: key.Name, Namespace: key.Namespace, Generation: 1},
		Spec:       v1alpha1.WeatherReportSpec{City: "Chapel <Hill>"},
	}
}

// setup returns a reconciler that talks to an in-memory API server.
func setup(t *testing.T, objs ...client.Object) (*WeatherReportReconciler, *fakeWeather) {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := errors.Join(clientgoscheme.AddToScheme(scheme), v1alpha1.AddToScheme(scheme)); err != nil {
		t.Fatal(err)
	}
	board := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: BoardName, Namespace: "weather-system"}}
	f := &fakeWeather{}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(append(objs, board)...).WithStatusSubresource(&v1alpha1.WeatherReport{}).Build()
	return &WeatherReportReconciler{Client: c, Weather: f, Refresh: 10 * time.Minute, BoardNamespace: "weather-system"}, f
}

func reconcile(t *testing.T, r *WeatherReportReconciler) ctrl.Result {
	t.Helper()
	res, err := r.Reconcile(context.Background(), ctrl.Request{NamespacedName: key})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func get[T client.Object](t *testing.T, r *WeatherReportReconciler, k client.ObjectKey, obj T) T {
	t.Helper()
	if err := r.Get(context.Background(), k, obj); err != nil {
		t.Fatal(err)
	}
	return obj
}

var cmKey = client.ObjectKey{Namespace: "default", Name: "chapel-hill-weather"}

func TestCreatesConfigMapAndStatus(t *testing.T) {
	r, f := setup(t, newReport())
	res := reconcile(t, r)
	if res.RequeueAfter <= 9*time.Minute || res.RequeueAfter > 10*time.Minute {
		t.Errorf("RequeueAfter = %s", res.RequeueAfter)
	}
	cm := get(t, r, cmKey, &corev1.ConfigMap{})
	if got := cm.Data["summary"]; got != "Chapel <Hill>: 20.0 C (68.0 F), clear sky" {
		t.Errorf("summary = %q", got)
	}
	if !strings.Contains(cm.Data["index.html"], "Chapel &lt;Hill&gt;") {
		t.Errorf("city not escaped: %s", cm.Data["index.html"])
	}
	report := get(t, r, key, &v1alpha1.WeatherReport{})
	if report.Status.Provider != "Fake" || !meta.IsStatusConditionTrue(report.Status.Conditions, "Ready") {
		t.Errorf("status = %+v", report.Status)
	}
	// A second run finds nothing to do: no new fetch.
	reconcile(t, r)
	if f.calls != 1 {
		t.Errorf("fetched %d times, want 1", f.calls)
	}
}

func TestRepairsConfigMapWithoutFetching(t *testing.T) {
	r, f := setup(t, newReport())
	reconcile(t, r)
	if err := r.Delete(context.Background(), get(t, r, cmKey, &corev1.ConfigMap{})); err != nil {
		t.Fatal(err)
	}
	reconcile(t, r)
	get(t, r, cmKey, &corev1.ConfigMap{})
	if f.calls != 1 {
		t.Errorf("fetched %d times, want 1", f.calls)
	}
}

func TestFetchesAgainWhenOldOrChanged(t *testing.T) {
	old := metav1.NewTime(time.Now().Add(-time.Hour))
	for name, change := range map[string]func(*v1alpha1.WeatherReport){
		"old weather":    func(w *v1alpha1.WeatherReport) { w.Status.LastUpdated = &old },
		"new city":       func(w *v1alpha1.WeatherReport) { w.Generation = 2 },
		"other provider": func(w *v1alpha1.WeatherReport) { w.Status.Provider = "Other" },
	} {
		now := metav1.Now()
		w := newReport()
		w.Status = v1alpha1.WeatherReportStatus{Provider: "Fake", LastUpdated: &now, Conditions: []metav1.Condition{
			{Type: "Ready", Status: metav1.ConditionTrue, ObservedGeneration: 1}}}
		change(w)
		r, f := setup(t, w)
		reconcile(t, r)
		if f.calls != 1 {
			t.Errorf("%s: fetched %d times, want 1", name, f.calls)
		}
	}
}

func TestFailureIsShownInStatus(t *testing.T) {
	r, f := setup(t, newReport())
	f.err = weather.ErrCityNotFound
	if res := reconcile(t, r); res.RequeueAfter != retryAfter {
		t.Errorf("RequeueAfter = %s", res.RequeueAfter)
	}
	c := meta.FindStatusCondition(get(t, r, key, &v1alpha1.WeatherReport{}).Status.Conditions, "Ready")
	if c == nil || c.Status != metav1.ConditionFalse || c.Reason != "CityNotFound" {
		t.Errorf("condition = %+v", c)
	}
	// The weather comes back.
	f.err = nil
	reconcile(t, r)
	if s := get(t, r, key, &v1alpha1.WeatherReport{}).Status; !meta.IsStatusConditionTrue(s.Conditions, "Ready") {
		t.Errorf("status = %+v", s)
	}
}

func TestDeletedReportIsFine(t *testing.T) {
	r, f := setup(t)
	reconcile(t, r)
	if f.calls != 0 {
		t.Error("fetched weather for a report that does not exist")
	}
}

var boardKey = client.ObjectKey{Namespace: "weather-system", Name: BoardName}

func TestConfigMapIsOwnedByReport(t *testing.T) {
	r, _ := setup(t, newReport())
	reconcile(t, r)
	owner := metav1.GetControllerOf(get(t, r, cmKey, &corev1.ConfigMap{}))
	if owner == nil || owner.Kind != "WeatherReport" || owner.Name != key.Name {
		t.Errorf("owner = %+v", owner)
	}
}

func TestDeleteCleansTheBoard(t *testing.T) {
	ctx := context.Background()
	r, _ := setup(t, newReport())
	reconcile(t, r)
	report := get(t, r, key, &v1alpha1.WeatherReport{})
	if !controllerutil.ContainsFinalizer(report, Finalizer) {
		t.Fatal("no finalizer")
	}
	// Someone else's line must survive.
	board := get(t, r, boardKey, &corev1.ConfigMap{})
	if board.Data["default.chapel-hill"] == "" {
		t.Fatalf("board = %v", board.Data)
	}
	board.Data["default.durham"] = "Durham"
	if err := r.Update(ctx, board); err != nil {
		t.Fatal(err)
	}

	if err := r.Delete(ctx, report); err != nil {
		t.Fatal(err)
	}
	get(t, r, key, &v1alpha1.WeatherReport{}) // still there: the finalizer holds it
	reconcile(t, r)
	if err := r.Get(ctx, key, report); !apierrors.IsNotFound(err) {
		t.Errorf("report still exists: %v", err)
	}
	if got := get(t, r, boardKey, &corev1.ConfigMap{}).Data; len(got) != 1 || got["default.durham"] == "" {
		t.Errorf("board = %v", got)
	}
}

func TestDeleteWorksWithoutBoard(t *testing.T) {
	ctx := context.Background()
	r, _ := setup(t, newReport())
	reconcile(t, r)
	if err := r.Delete(ctx, get(t, r, boardKey, &corev1.ConfigMap{})); err != nil {
		t.Fatal(err)
	}
	if err := r.Delete(ctx, get(t, r, key, &v1alpha1.WeatherReport{})); err != nil {
		t.Fatal(err)
	}
	reconcile(t, r)
	if err := r.Get(ctx, key, &v1alpha1.WeatherReport{}); !apierrors.IsNotFound(err) {
		t.Errorf("report still exists: %v", err)
	}
}
