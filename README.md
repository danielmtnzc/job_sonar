# JobSonar

Aplicación de escritorio para Windows y Linux que busca ofertas de empleo con tu propia IA (Gemini, ChatGPT o Claude) y te ayuda a seguirlas.

![Pantalla principal, con datos de ejemplo inventados](https://aevloop.com/jobsonar/captura.png)

*Captura con datos de ejemplo: las empresas y ofertas son inventadas.*

## Descargar

**[Página de descarga](https://aevloop.com/jobsonar/)**

**[Descargar la última versión](https://github.com/danielmtnzc/job_sonar/releases/latest)** .

### Windows

Descarga `JobSonar.exe` y ábrelo.

Como el programa no está firmado, Windows puede avisar de «editor desconocido»: pulsa **Más información → Ejecutar de todas formas**. Acepta instalar y tendrás el icono en el escritorio y en el menú Inicio.

### Linux (64 bits)

Descarga `JobSonar-linux.tar.gz` y, en un terminal, desde la carpeta donde esté:

```sh
tar xzf JobSonar-linux.tar.gz && ./JobSonar
```

Acepta instalar y JobSonar aparecerá en el menú de aplicaciones. Para desinstalar, clic derecho en su icono → **Desinstalar JobSonar**, o `~/.local/bin/jobsonar --uninstall`.

## Actualizaciones

Al abrirse, JobSonar consulta en GitHub cuál es la última versión publicada. Si hay una más nueva, muestra un aviso con el botón **Descargar**: baja la versión nueva, ábrela igual que la primera vez y acepta actualizar. No se envían datos tuyos en esa consulta.

## Requisitos

- Windows 10 u 11 de 64 bits con WebView2 (Windows 11 ya lo incluye).
- O Linux de 64 bits. La ventana usa Chrome, Chromium, Edge o Brave; sin ninguno, se abre en tu navegador.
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

Después de buscar, JobSonar lee la página de cada anuncio y manda al Archivo, como «Cerrada automáticamente», los que ya están cerrados. Los que no puede leer (por ejemplo, si el portal pide un CAPTCHA) salen como «Sin comprobar»: ábrelos para verlo.

## Tus datos

Se guardan en tu equipo: en `%LOCALAPPDATA%\JobSonar` (Windows) o `~/.local/share/JobSonar` (Linux). El texto de tu CV se envía a la IA que elijas para buscar y valorar ofertas, y queda sujeto a sus condiciones.

En preferencias puedes **exportar** e **importar** tus datos. Al desinstalar se borran el programa y esos datos.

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
| `uninstall.go` | Desinstalador de Windows |
| `update.go` | Aviso de versión nueva (la constante `version` debe coincidir con la etiqueta de la release) |
| `linux.go` | Ventana, instalación y desinstalador en Linux. Solo el servidor: `go run . --servir <carpeta>` |
| `gen/main.go` | Icono e información del `.exe` |
| `*_test.go`, `web_test.mjs` | Tests: `go test ./...` y `node --test` |

**Publicar una versión:** actualiza `version` en `update.go` y crea una *release* en GitHub. La acción «Publicar» compila las versiones de Windows y Linux y las adjunta.

No subas `datos.json` ni copias exportadas: contienen tu CV.

## Contacto

[aevloop.dev@gmail.com](mailto:aevloop.dev@gmail.com)

## Licencia

[MIT](LICENSE). Las librerías incluidas mantienen las suyas: [THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md).
