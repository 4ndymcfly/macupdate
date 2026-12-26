<div align="center">

[English](README.md) · **Español**

<img src="assets/logo.svg" width="112" alt="Logo de macupdate">

# macupdate

**Tu Mac, al día y de un vistazo.**<br>
Un solo panel de terminal para Homebrew, la App Store, Claude Code, Codex, macOS y los restos que van dejando.

![macOS](https://img.shields.io/badge/macOS-27-14121f?logo=apple) ![Go](https://img.shields.io/badge/Go-1.27-0e7490?logo=go&logoColor=white) ![Zsh](https://img.shields.io/badge/zsh-script-6d28d9) ![Licencia](https://img.shields.io/badge/licencia-MIT-15803d)

<img src="assets/demo-es.gif" width="860" alt="El panel de macupdate actualizando varios paquetes, con el progreso y la velocidad de descarga en directo">

<sub>Todas las capturas muestran datos inventados. Pruébalo con <code>macupdate-tui --demo</code>: no toca nada.</sub>

</div>

## Qué hace

- **Lo consulta todo a la vez**: fórmulas y casks de Homebrew, apps de la App Store, Claude Code, Codex, actualizaciones de macOS y snapshots locales de Time Machine.
- **Actualiza lo que elijas**, con el progreso en directo, y después comprueba la versión instalada.
- **Respeta tus apps abiertas**: pregunta antes de cerrar una ventana que estés usando y deja cada app como estaba.
- **Limpia temporales, si quieres**: cachés del navegador y de desarrollo, descargas antiguas, restos de instalaciones a medias y sus propios logs viejos. El panel enseña qué se borraría y cuánto ocupa antes de borrar nada.
- **Explica los fallos** con palabras claras: qué ha pasado, qué significa y qué hacer.
- **Español e inglés**, según el idioma de tu Mac.

## El panel

`macupdate-tui` es el corazón del proyecto: con teclado y ratón, en terminales oscuros y claros.

<img src="assets/dashboard-dark-es.png" alt="Panel: estado de cada componente y lista de actualizaciones pendientes">

<table>
<tr>
<td width="50%"><img src="assets/last-run-dark-es.png" alt="Última ejecución: por qué falló una actualización"><br><b>Última</b>: qué falló, por qué y qué hacer</td>
<td width="50%"><img src="assets/cleanup-dark-es.png" alt="Ventana de limpieza"><br><b>Limpieza</b>: temporales, cachés y versiones antiguas; nada se borra hasta que confirmes</td>
</tr>
<tr>
<td><img src="assets/history-dark-es.png" alt="Historial con gráficas"><br><b>Historial</b>: cada ejecución, su duración y el espacio liberado</td>
<td><img src="assets/storage-dark-es.png" alt="Vista de espacio"><br><b>Espacio</b>: qué ocupa cada cosa</td>
</tr>
</table>

| Tecla | Acción | Tecla | Acción |
|---|---|---|---|
| `↑` `↓` | mover | `c` | limpiar temporales |
| `espacio` / `a` | marcar uno / todos | `u` | refrescar el índice de Homebrew |
| `intro` | actualizar lo marcado | `s` | parar tras el elemento actual |
| `1`–`6` | cambiar de pestaña | `?` | todos los atajos |

## La versión de consola

¿Prefieres un solo comando? `macupdate` da la vuelta completa, actualiza **y limpia**, de una vez, pide la autorización de administrador una sola vez y deja un resumen. También acepta tu contraseña.

<img src="assets/console-es.png" width="720" alt="Versión de consola de macupdate con su resumen final">

```sh
macupdate --dry-run            # solo consulta: sin sudo, sin instalar ni borrar nada
macupdate --no-cleanup         # actualiza, no borra nada
macupdate --only brew,mas      # solo algunos componentes
```

## Instalación

Necesitas [Homebrew](https://brew.sh) y Go. [`mas`](https://github.com/mas-cli/mas) es opcional, para las apps de la App Store. Hecho y probado en macOS 27 con Apple Silicon; no se ha probado en otras versiones.

```sh
brew install go mas
git clone https://github.com/4ndymcfly/macupdate.git
cd macupdate
make install                   # copia macupdate-tui y macupdate en ~/.local/bin
macupdate-tui --demo           # échale un vistazo sin tocar nada
```

Si no encuentra el comando, añade `~/.local/bin` a tu `PATH`. `make uninstall` quita los dos comandos.

### Ajustes (opcional)

```sh
mkdir -p ~/.config/macupdate
cp config.example.zsh ~/.config/macupdate/config.zsh
```

Las dos versiones comparten ese archivo: apps que forzar por Homebrew, casks que no tocar, idioma y cuántos logs guardar. [`config.example.zsh`](config.example.zsh) explica cada opción. La versión de consola lo ejecuta como código zsh, así que pon ahí solo tus propios ajustes. Sin él, todo funciona con las listas vacías.

## Aprobar con Touch ID o Apple Watch

Las apps de la App Store, algunos casks y los snapshots de Time Machine necesitan permisos de administrador. En el panel no hay dónde escribir una contraseña, así que depende de que `sudo` se apruebe con **Touch ID** o con tu **Apple Watch**. Si no, usa la versión de consola para esos elementos.

**Touch ID** (no probado con el panel: mi Mac no tiene sensor). Crea `/etc/pam.d/sudo_local` a partir de la plantilla de Apple y descomenta la línea de `pam_tid.so`:

```sh
sudo cp -n /etc/pam.d/sudo_local.template /etc/pam.d/sudo_local
sudo nano /etc/pam.d/sudo_local
```

**Apple Watch** (lo que uso a diario), con el módulo de código abierto [pam-watchid](https://github.com/mostpinkest/pam-watchid). Los pasos, cómo comprobarlo y cómo deshacerlo están en mi guía: [**sudo con tu Apple Watch**](https://github.com/4ndymcfly/sudo-apple-watch/blob/main/README.es.md). `pam-watchid` no es obra mía: todo el mérito es de [sus autores](#créditos).

## Qué borra

El panel solo borra lo que marques en la ventana de limpieza. **La versión de consola limpia al final de cada ejecución**, salvo que uses `--no-cleanup`.

| Elemento | Qué se va | Qué se queda |
|---|---|---|
| Homebrew | descargas, versiones antiguas, dependencias sin uso | los paquetes instalados |
| Claude Code | versiones antiguas | la activa y las que estén en uso |
| npm | entradas de caché dañadas o huérfanas | la caché válida |
| Time Machine | **snapshots locales** del disco principal | las copias de tu disco externo |
| Podcasts | episodios descargados y en streaming | la biblioteca y por dónde ibas |
| Safari y Chrome (solo en el panel) | la caché | historial, sesiones y contraseñas |
| Desarrollo | caché de compilación de Go, instaladores y restos de VS Code, análisis de Mole | código, extensiones y ajustes |
| Logs de macupdate | los más antiguos | los 5 últimos (puedes cambiarlo) |

> [!WARNING]
> Si no tienes un disco externo de Time Machine, los snapshots locales pueden ser tu única forma de recuperar un archivo borrado. Deja Time Machine sin marcar en el panel, o usa `--no-cleanup` en la consola.

## Cómo funciona

- El panel está escrito en Go con [Bubble Tea](https://github.com/charmbracelet/bubbletea). Las consultas y los cambios pasan por dos listas cerradas de comandos permitidos: cualquier otro se rechaza.
- La versión de consola es un script de zsh independiente. Las dos comparten el bloqueo, los ajustes, los logs y el historial de `~/Library/Logs/macupdate`, así que nunca se ejecutan a la vez.
- macupdate no recoge ni envía nada: solo llama a las herramientas que ya tienes.

```sh
make test                      # panel y script, en los dos idiomas, con comandos simulados
```

## Créditos

- [Bubble Tea, Bubbles y Lip Gloss](https://github.com/charmbracelet), de Charm; [creack/pty](https://github.com/creack/pty).
- [mas](https://github.com/mas-cli/mas), la App Store desde el terminal.
- Aprobación con el Apple Watch: [mostpinkest/pam-watchid](https://github.com/mostpinkest/pam-watchid), un fork de [biscuitehh/pam-watchid](https://github.com/biscuitehh/pam-watchid), que a su vez es un fork de [Reflejo/pam-touchID](https://github.com/Reflejo/pam-touchID).

macupdate es un proyecto independiente, sin relación con Apple, Homebrew, Anthropic ni OpenAI.

## Licencia

[MIT](LICENSE)
