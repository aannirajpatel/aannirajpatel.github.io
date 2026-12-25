// Package controller holds the reconcile loop: make the cluster match every WeatherReport.
package controller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"time"

	"github.com/go-logr/logr"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	v1alpha1 "gdgchapelhill.dev/weather-operator/api/v1alpha1"
	"gdgchapelhill.dev/weather-operator/internal/weather"
)

const (
	retryAfter = time.Minute // wait this long after a failed fetch

	// Finalizer on a report means: do not delete it before this operator has cleaned up. (Session 10)
	Finalizer = "weather.gdgchapelhill.dev/board"
	// BoardName is one shared ConfigMap with a line for every report in the cluster. (Session 10)
	BoardName = "weather-board"
)

// WeatherReportReconciler keeps one ConfigMap per WeatherReport up to date.
type WeatherReportReconciler struct {
	client.Client
	Weather weather.Provider
	Refresh time.Duration // how old the weather may get
	// BoardNamespace is where the weather board lives: next to the operator. (Session 10)
	BoardNamespace string
}

// Reconcile runs every time a WeatherReport changes, and again when its weather gets old.
// It gets only a name. It looks at the world, compares, and fixes what is different.
func (r *WeatherReportReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx)

	// 1. Read the desired state. If the report is gone, there is nothing to do.
	var report v1alpha1.WeatherReport
	if err := r.Get(ctx, req.NamespacedName, &report); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	// NEW in Session 10: someone asked to delete this report. Clean up, then let it go.
	if !report.DeletionTimestamp.IsZero() {
		return ctrl.Result{}, r.cleanUp(ctx, &report)
	}
	// NEW in Session 10: put our finalizer on the report before we write anything for it.
	if controllerutil.AddFinalizer(&report, Finalizer) {
		if err := r.Update(ctx, &report); err != nil {
			return ctrl.Result{}, err
		}
	}

	// 2. Fetch the weather, but only if what we have is missing, old or for another city.
	if r.needsFetch(&report) {
		now, err := r.Weather.Current(ctx, report.Spec.City)
		if err != nil {
			log.Info("could not get the weather", "city", report.Spec.City, "reason", err.Error())
			return ctrl.Result{RequeueAfter: retryAfter}, r.saveFailure(ctx, &report, err)
		}
		log.Info("fetched the weather", "city", report.Spec.City, "temperature", now.Temperature(), "weather", now.Description)
		if err := r.saveWeather(ctx, &report, now); err != nil {
			return ctrl.Result{}, err
		}
	}

	// 3. Make the ConfigMap match. This does nothing if it already does.
	if err := r.syncConfigMap(ctx, &report); err != nil {
		return ctrl.Result{}, err
	}

	// NEW in Session 10: put our line on the shared board.
	line := configMapData(&report)["summary"]
	if err := r.setBoardLine(ctx, &report, &line); err != nil {
		return ctrl.Result{}, fmt.Errorf("write the weather board: %w", err)
	}

	// 4. Come back when the weather is old.
	return ctrl.Result{RequeueAfter: r.Refresh - time.Since(report.Status.LastUpdated.Time)}, nil
}

func (r *WeatherReportReconciler) needsFetch(report *v1alpha1.WeatherReport) bool {
	s := report.Status
	ready := meta.FindStatusCondition(s.Conditions, v1alpha1.ConditionReady)
	return ready == nil || ready.Status != metav1.ConditionTrue ||
		ready.ObservedGeneration != report.Generation || // the spec changed since we last looked
		s.Provider != r.Weather.Name() ||
		s.LastUpdated == nil || time.Since(s.LastUpdated.Time) >= r.Refresh
}

func (r *WeatherReportReconciler) saveWeather(ctx context.Context, report *v1alpha1.WeatherReport, now weather.Current) error {
	fetched := metav1.Now()
	report.Status.Temperature = now.Temperature()
	report.Status.Weather = now.Description
	report.Status.Provider = r.Weather.Name()
	report.Status.LastUpdated = &fetched
	meta.SetStatusCondition(&report.Status.Conditions, metav1.Condition{
		Type: v1alpha1.ConditionReady, Status: metav1.ConditionTrue, Reason: "Fetched",
		Message: "Got the weather from " + r.Weather.Name(), ObservedGeneration: report.Generation,
	})
	return r.Status().Update(ctx, report)
}

func (r *WeatherReportReconciler) saveFailure(ctx context.Context, report *v1alpha1.WeatherReport, cause error) error {
	reason := "FetchFailed"
	if errors.Is(cause, weather.ErrCityNotFound) {
		reason = "CityNotFound"
	}
	// If the spec changed, the old numbers are for another city: drop them. Otherwise keep the last good ones.
	ready := meta.FindStatusCondition(report.Status.Conditions, v1alpha1.ConditionReady)
	if ready != nil && ready.ObservedGeneration != report.Generation {
		report.Status = v1alpha1.WeatherReportStatus{Conditions: report.Status.Conditions}
	}
	changed := meta.SetStatusCondition(&report.Status.Conditions, metav1.Condition{
		Type: v1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: reason,
		Message: cause.Error(), ObservedGeneration: report.Generation,
	})
	if !changed {
		return nil
	}
	return r.Status().Update(ctx, report)
}

// syncConfigMap creates or updates the ConfigMap "<report name>-weather".
func (r *WeatherReportReconciler) syncConfigMap(ctx context.Context, report *v1alpha1.WeatherReport) error {
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: report.Name + "-weather", Namespace: report.Namespace}}
	result, err := controllerutil.CreateOrUpdate(ctx, r.Client, cm, func() error {
		cm.Data = configMapData(report)
		// NEW in Session 10: the report owns this ConfigMap. Kubernetes deletes it after the report.
		return ctrl.SetControllerReference(report, cm, r.Scheme())
	})
	if err != nil {
		return fmt.Errorf("sync ConfigMap: %w", err)
	}
	if result != controllerutil.OperationResultNone {
		logf.FromContext(ctx).Info("ConfigMap "+string(result), "configMap", cm.Name)
	}
	return nil
}

// cleanUp removes what Kubernetes cannot clean up for us, then takes our finalizer off. (Session 10)
func (r *WeatherReportReconciler) cleanUp(ctx context.Context, report *v1alpha1.WeatherReport) error {
	if !controllerutil.ContainsFinalizer(report, Finalizer) {
		return nil // we are done; someone else may still be cleaning up
	}
	// A board that is already gone is fine: the line is gone too.
	if err := r.setBoardLine(ctx, report, nil); client.IgnoreNotFound(err) != nil {
		return fmt.Errorf("clean the weather board: %w", err) // the report stays until this works
	}
	logf.FromContext(ctx).Info("removed the report from the weather board")
	controllerutil.RemoveFinalizer(report, Finalizer)
	return client.IgnoreNotFound(r.Update(ctx, report))
}

// setBoardLine writes one line of the shared board. A nil line removes it.
// It sends only that line, so reports never overwrite each other. (Session 10)
func (r *WeatherReportReconciler) setBoardLine(ctx context.Context, report *v1alpha1.WeatherReport, line *string) error {
	patch, err := json.Marshal(map[string]any{
		"data": map[string]*string{report.Namespace + "." + report.Name: line},
	})
	if err != nil {
		return err
	}
	board := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: BoardName, Namespace: r.BoardNamespace}}
	return r.Patch(ctx, board, client.RawPatch(types.MergePatchType, patch))
}

func configMapData(report *v1alpha1.WeatherReport) map[string]string {
	s := report.Status
	updated := s.LastUpdated.UTC().Format("2006-01-02 15:04 UTC")
	return map[string]string{
		"city":        report.Spec.City,
		"temperature": s.Temperature,
		"weather":     s.Weather,
		"summary":     fmt.Sprintf("%s: %s, %s", report.Spec.City, s.Temperature, s.Weather),
		"index.html": fmt.Sprintf("<h1>%s</h1>\n<p>%s, %s</p>\n<p>Updated %s. Weather data by %s.</p>\n",
			html.EscapeString(report.Spec.City), s.Temperature, html.EscapeString(s.Weather), updated, s.Provider),
	}
}

// SetupWithManager says which objects wake this controller up.
func (r *WeatherReportReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&v1alpha1.WeatherReport{}).
		// NEW in Session 10: also wake up when a ConfigMap we own changes.
		Owns(&corev1.ConfigMap{}).
		// Short log lines: only the name of the report.
		WithLogConstructor(func(req *ctrl.Request) logr.Logger {
			if req == nil {
				return mgr.GetLogger()
			}
			return mgr.GetLogger().WithValues("report", req.Name)
		}).
		Complete(r)
}
