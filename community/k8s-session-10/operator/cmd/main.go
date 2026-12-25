// The weather operator: one program that watches WeatherReports and acts on them.
package main

import (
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

	v1alpha1 "gdgchapelhill.dev/weather-operator/api/v1alpha1"
	"gdgchapelhill.dev/weather-operator/internal/controller"
	"gdgchapelhill.dev/weather-operator/internal/weather"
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

	// The manager connects to the API server, keeps a local copy of what we watch, and runs our loop.
	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), ctrl.Options{
		Scheme:                 scheme,
		HealthProbeBindAddress: ":8081",
		Metrics:                metricsserver.Options{BindAddress: "0"}, // off, to keep the lab small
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

	exitOn(mgr.AddHealthzCheck("ping", healthz.Ping), "add health check")
	exitOn(mgr.AddReadyzCheck("ping", healthz.Ping), "add ready check")
	exitOn(mgr.Start(ctrl.SetupSignalHandler()), "run")
}

func exitOn(err error, doing string) {
	if err != nil {
		ctrl.Log.Error(err, "could not "+doing)
		os.Exit(1)
	}
}
