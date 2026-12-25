# Weather operator, as of Session 11

A small Kubernetes operator in Go, for the GDG Chapel Hill Kubernetes Learning Series. It uses controller-runtime and the usual Kubebuilder folder layout.

| Folder | What it is |
|---|---|
| `api/v1alpha1` | The WeatherReport type |
| `internal/weather` | Asks Open-Meteo, or OpenWeatherMap if there is an API key |
| `internal/controller` | The reconcile loop |
| `internal/webhook` | Changes Pods on their way in, and makes the certificate |
| `cmd` | Start-up |
| `config` | The YAML: `kubectl apply -k operator/config` |

Build it with Docker (no Go needed): `docker build -t weather-operator:session-11 operator`

## Only if you have Go and want to change it

Run the tests from this folder:

```
go test ./...
```

After a change in `api/`, generate the CRD and `zz_generated.deepcopy.go` again:

```
go run sigs.k8s.io/controller-tools/cmd/controller-gen@v0.23.0 object crd:generateEmbeddedObjectMeta=false paths=./api/v1alpha1 output:crd:dir=config/crd
```

Weather data by Open-Meteo.com (CC BY 4.0).
