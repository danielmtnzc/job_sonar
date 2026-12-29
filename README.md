# JobSonar

Aplicación de escritorio para Windows que busca ofertas de empleo con tu propia IA (Gemini, ChatGPT o Claude) y te ayuda a seguirlas.

![Pantalla principal, con datos de ejemplo inventados](https://aevloop.com/jobsonar/captura.png)

*Captura con datos de ejemplo: las empresas y ofertas son inventadas.*

## Descargar

**[Página de descarga](https://aevloop.com/jobsonar/)**

**[Descargar la última versión](https://github.com/danielmtnzc/job_sonar/releases/latest)** y abre `JobSonar.exe`.

Como el programa no está firmado, Windows puede avisar de «editor desconocido»: pulsa **Más información → Ejecutar de todas formas**. Acepta instalar y tendrás el icono en el escritorio y en el menú Inicio.

Si usabas la versión anterior, llamada **Mis Ofertas**, cierra la aplicación y abre `JobSonar.exe`: tus datos se conservan.

## Actualizaciones

Al abrirse, JobSonar consulta en GitHub cuál es la última versión publicada. Si hay una más nueva, muestra un aviso con el botón **Descargar**: baja el nuevo `JobSonar.exe`, ábrelo y acepta actualizar. No se envían datos tuyos en esa consulta.

## Requisitos

- Windows 10 u 11 de 64 bits con WebView2 (Windows 11 ya lo incluye).
- La herramienta de línea de órdenes de tu IA, instalada y con tu sesión iniciada:

| IA | Herramienta | Orden |
|---|---|---|
| Gemini | Antigravity CLI | `agy` |
| ChatGPT | Codex CLI | `codex` |
| Claude | Claude Code | `claude` |

El uso de la IA depende de tu cuenta y de sus límites. Probado en un caso real con Gemini, ChatGPT y Claude.

La sesión de estas herramientas es propia: haber entrado en la web o en la app de tu IA no basta. Si caduca, la aplicación te muestra un botón para volver a entrar.

## Primeros pasos

1. Abre preferencias (icono de ajustes, arriba).
2. Sube tu CV en PDF o Word y rellena puestos, modalidad y ubicación.
3. En **Hoy**, elige la IA y pulsa **Buscar ofertas**.

Comprueba siempre que cada anuncio sigue abierto: la IA puede equivocarse.

## Tus datos

Se guardan en tu equipo, en `%LOCALAPPDATA%\JobSonar`. El texto de tu CV se envía a la IA que elijas para buscar y valorar ofertas, y queda sujeto a sus condiciones.

En preferencias puedes **exportar** e **importar** tus datos. Al desinstalar (Configuración → Aplicaciones, o menú Inicio) se borran el programa y esos datos.

## Para desarrolladores

Con [Go](https://go.dev/dl/) reciente, en `cmd`:

```bat
go mod tidy
go run ./gen
set GOOS=windows
set GOARCH=amd64
go build -trimpath -ldflags="-H windowsgui -s -w" -o JobSonar.exe .
```

| Archivo | Qué hace |
|---|---|
| `web/app.html` | Toda la interfaz |
| `server.go` | Servidor local, datos y llamada a la IA |
| `win.go` | Ventana, instalación y accesos directos |
| `uninstall.go` | Desinstalador |
| `update.go` | Aviso de versión nueva (la constante `version` debe coincidir con la etiqueta de la release) |
| `migrate.go` | Traspaso de datos desde Mis Ofertas |
| `other.go` | Versión sin ventana para probar en Linux: `go run . <carpeta-de-datos>` |
| `gen/main.go` | Icono e información del `.exe` |

**Publicar una versión:** actualiza `version` en `update.go` y crea una *release* en GitHub. La acción «Publicar» compila el `.exe` y lo adjunta.

No subas `datos.json` ni copias exportadas: contienen tu CV.

## Contacto

[aevloop.dev@gmail.com](mailto:aevloop.dev@gmail.com)

## Licencia

[MIT](LICENSE). Las librerías incluidas mantienen las suyas: [THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md).
