#!/bin/zsh
# macupdate — Actualiza Homebrew (fórmulas y casks), las apps de la App Store,
# Claude Code y Codex; informa de actualizaciones de macOS; limpia lo que sobra y
# borra los snapshots locales de Time Machine. Solo pregunta antes de cerrar una app
# de primer plano (las de la barra de menús se cierran y se reabren solas).
# La autorización de administrador se pide UNA vez al inicio: contraseña, Touch ID o
# Apple Watch, según cómo tengas configurado sudo.
#
# En pantalla: una línea por componente, progreso en vivo y un resumen final.
# La salida completa de cada comando queda en el log.
# https://github.com/4ndymcfly/macupdate

set -uo pipefail
VERSION=2.0.0

# --- Configuración ------------------------------------------------------------
DRY=0 CLEAN=1 VERBOSE=0
LOG_KEEP=5
# Tus listas van en el archivo de configuración, que comparte el panel (macupdate-tui).
# Todas son opcionales; config.example.zsh explica cada una.
UI_LANG=auto       # auto, en o es
GREEDY_CASKS=()    # casks con auto_updates que se actualizan igualmente desde Homebrew
MANUAL_CASKS=()    # casks con instalador manual: solo se avisa de que hay versión nueva
PKG_APPS=()        # casks .pkg: su JSON no dice qué .app instalan ("cask:/ruta/App.app")
RELAUNCH_CASKS=()  # agentes de la barra de menús que no vuelven solos ("cask:etiqueta:/ruta.app")
CONFIG_FILE=${MACUPDATE_CONFIG:-$HOME/.config/macupdate/config.zsh}
if [[ -r $CONFIG_FILE ]]; then
  source "$CONFIG_FILE" || { echo "macupdate: $CONFIG_FILE"; exit 2; }
fi
QUIT_WAIT=20   # segundos de espera a que una app se cierre
QUERY_LIMIT=120
UPDATE_LIMIT=1800
COMPONENTS=(brew mas claude codex macos podcasts dev tm)
ONLY=()

# --- Idioma -------------------------------------------------------------------
# Los textos están en español y son la clave de su traducción. MACUPDATE_LANG manda
# sobre UI_LANG y, si no se indica ninguno, se usa el idioma del Mac.
# Lo que se guarda para compararlo después (el estado del historial) no se traduce.
ENGLISH=0 DATE_FMT='+%d/%m/%Y %H:%M' AWK_LOCALE=es_ES.UTF-8
ui=${MACUPDATE_LANG:-$UI_LANG}
[[ $ui == auto ]] && ui=$(/usr/bin/defaults read -g AppleLanguages 2>/dev/null | grep -oE '[a-z]{2}' | head -n 1)
[[ ${ui:-${LANG:-en}} == es* ]] || { ENGLISH=1 DATE_FMT='+%Y-%m-%d %H:%M' AWK_LOCALE=C; }
typeset -A EN=(
  'Falta la lista de --only'
    'The --only list is missing'
  'Opción desconocida: %s'
    'Unknown option: %s'
  'Componente desconocido en --only: %s (válidos: %s)'
    'Unknown component in --only: %s (valid: %s)'
  'No ejecutes macupdate como root'
    'Do not run macupdate as root'
  'No se pudo obtener el bloqueo de macupdate'
    'macupdate is already running: could not get its lock'
  'pendiente'
    'pending'
  'pendientes'
    'pending'
  'actualizado'
    'updated'
  'actualizados'
    'updated'
  'actualizada'
    'updated'
  'actualizadas'
    'updated'
  'versión borrada'
    'version deleted'
  'versiones borradas'
    'versions deleted'
  'antiguo eliminado'
    'old one deleted'
  'antiguos eliminados'
    'old ones deleted'
  'ejecución'
    'run'
  'ejecuciones'
    'runs'
  'actualización'
    'update'
  'actualizaciones'
    'updates'
  'trabajando'
    'working'
  'Reintentando %s'
    'Retrying %s'
  '--- consulta: %s (código %s) ---'
    '--- query: %s (code %s) ---'
  '(sin salida)'
    '(no output)'
  '(%s líneas, %s caracteres: no se guardan)'
    '(%s lines, %s characters: not kept)'
  'Tiempo máximo agotado'
    'Time limit reached'
  '--- salida de: %s (código %s) ---'
    '--- output of: %s (code %s) ---'
  'Falta '\''%s'\'' en el PATH.'
    ''\''%s'\'' was not found in your PATH.'
  '(solo: %s)'
    '(only: %s)'
  'macupdate · iniciando'
    'macupdate · starting'
  'Espacio libre APFS al empezar: %s bytes'
    'APFS free space at start: %s bytes'
  'Espacio libre APFS al terminar: %s bytes'
    'APFS free space at end: %s bytes'
  'Simulación con índices locales: sin sudo, sin instalaciones y sin limpieza'
    'Dry run with the local index: no sudo, no installs, no cleanup'
  'Autoriza con tu contraseña, Touch ID o Apple Watch…'
    'Approve with your password, Touch ID or Apple Watch…'
  'Permisos'
    'Permissions'
  'autorizados para toda la ejecución'
    'granted for the whole run'
  'no se pudo mantener la autorización de administrador'
    'the administrator approval could not be kept'
  '[s/N]'
    '[y/N]'
  '%s está abierta: guarda tus datos. ¿La cierro y actualizo %s?'
    '%s is open: save your work. Close it and update %s?'
  'omitida: %s está abierta'
    'skipped: %s is open'
  'omitida: %s no se ha cerrado'
    'skipped: %s did not close'
  'cerrada para actualizar: %s (%s)'
    'closed for the update: %s (%s)'
  'abierta por el instalador, se cierra: %s'
    'opened by the installer, closing it: %s'
  'cargada de nuevo en la barra de menús'
    'back in the menu bar'
  'reabierta'
    'reopened'
  'no se pudo reabrir (ábrela a mano)'
    'could not reopen (open it yourself)'
  'cerrada (la abrió el instalador)'
    'closed (the installer had opened it)'
  'la abrió el instalador y no se ha cerrado'
    'opened by the installer and did not close'
  'versión sin confirmar (instalado: %s)'
    'version not confirmed (installed: %s)'
  'no se pudo actualizar'
    'could not be updated'
  'relanzada en la barra de menús'
    'relaunched in the menu bar'
  'no se pudo relanzar (ábrela a mano)'
    'could not relaunch (open it yourself)'
  'no se pudieron actualizar los índices'
    'the index could not be updated'
  'fórmulas'
    'formulae'
  'casks instalados'
    'installed casks'
  'no se pudo consultar: %s'
    'could not check: %s'
  'instálala a mano'
    'install it yourself'
  'al día · fórmulas, casks y CLI'
    'up to date · formulae, casks and CLIs'
  '(simulación, no se instalan)'
    '(dry run, not installed)'
  '%s de %s actualizados'
    '%s of %s updated'
  '%s de %s actualizadas'
    '%s of %s updated'
  'no se pudo consultar qué hay pendiente'
    'could not check what is pending'
  'al día'
    'up to date'
  'versión sin confirmar'
    'version not confirmed'
  'falta mas, se omite: brew install mas'
    'needs mas, skipped: brew install mas'
  'no está instalado'
    'not installed'
  '%s (simulación: sin consultar el actualizador)'
    '%s (dry run: updater not asked)'
  'sesiones de %s'
    '%s sessions'
  'servidor al día'
    'server up to date'
  'servidor sin confirmar (instalado %s, CLI %s)'
    'server not confirmed (installed %s, CLI %s)'
  'servidor'
    'server'
  'no instalado'
    'not installed'
  'codex (servidor)'
    'codex (server)'
  'servidor sin actualizar (instalado: %s): %s; reinténtalo con: codex app-server daemon update'
    'server not updated (installed: %s): %s; retry with: codex app-server daemon update'
  'versión del servidor sin confirmar tras actualizar'
    'server version not confirmed after the update'
  'reintentando el servidor en segundo plano'
    'retrying the background server'
  'el reintento terminó bien, pero no se encuentra el servidor (%s)'
    'the retry ended well, but the server was not found (%s)'
  'servidor %s distinto del CLI %s'
    'server %s differs from CLI %s'
  '(el primer intento falló: %s; actualizado en el reintento)'
    '(first attempt failed: %s; updated on retry)'
  '(se actualizó en el primer intento pese al error)'
    '(updated on the first attempt despite the error)'
  'softwareupdate no disponible'
    'softwareupdate not available'
  'no se pudo consultar (softwareupdate, código %s)'
    'could not check (softwareupdate, code %s)'
  'disponible: %s · no se instala (Ajustes → General → Actualización de software)'
    'available: %s · not installed (System Settings → General → Software Update)'
  'respuesta no reconocida (ver log)'
    'unrecognised output (see the log)'
  'consulta final fallida: %s'
    'final check failed: %s'
  'Verificación'
    'Verification'
  'siguen pendientes:'
    'still pending:'
  'nada pendiente en %s'
    'nothing pending in %s'
  '(incidencia en %s)'
    '(problem in %s)'
  'brew autoremove falló'
    'brew autoremove failed'
  'brew cleanup falló'
    'brew cleanup failed'
  'npm cache verify falló'
    'npm cache verify failed'
  'limpio'
    'clean'
  'Desarrollo'
    'Developer'
  '%s huérfanas'
    '%s orphans'
  'versiones antiguas de Claude'
    'old Claude versions'
  'no se encuentra la versión activa, no se borra nada'
    'active version not found, nothing deleted'
  'destino inesperado'
    'unexpected target'
  'lsof no confirmó los archivos abiertos, se conserva todo'
    'lsof could not confirm the open files, keeping everything'
  'cambió la versión activa'
    'the active version changed'
  'lsof (versiones de Claude en uso)'
    'lsof (Claude versions in use)'
  '(%s en uso)'
    '(%s in use)'
  'npm verificada'
    'npm verified'
  'la caché no está donde se esperaba, no se borra nada'
    'the cache is not where it should be, nothing deleted'
  'macOS no da permiso para ver su caché'
    'macOS does not allow reading its cache'
  'no se pudo saber si está abierta, no se borra nada'
    'could not tell whether it is open, nothing deleted'
  'no se pudieron borrar todos los episodios'
    'some episodes could not be deleted'
  '(está abierta)'
    '(it is open)'
  'episodios de Podcasts'
    'Podcasts episodes'
  'una caché no está donde se esperaba, no se borra nada'
    'a cache is not where it should be, nothing deleted'
  'midiendo cachés de desarrollo'
    'measuring developer caches'
  'caché de %s'
    '%s cache'
  'caché de %s: no se pudo borrar toda'
    '%s cache: could not delete all of it'
  'copia en curso, se omite para no interrumpirla'
    'backup in progress, skipped so as not to interrupt it'
  'estado de Time Machine desconocido'
    'Time Machine status unknown'
  'no se pudieron consultar los snapshots'
    'could not list the snapshots'
  'ningún snapshot local'
    'no local snapshots'
  'fallo al borrar'
    'could not delete them'
  'borrado sin verificar'
    'deletion not verified'
  'no se pudieron borrar %s (%s)'
    'could not delete %s (%s)'
  'eliminado'
    'deleted'
  'eliminados'
    'deleted'
  'midiendo el espacio liberado'
    'measuring the space freed'
  '%s liberados'
    '%s freed'
  'espacio liberado no medible'
    'space freed not measurable'
  'Limpieza'
    'Cleanup'
  'omitido: se perdió la autorización de administrador'
    'skipped: the administrator approval was lost'
  'rotación de logs incompleta'
    'log rotation incomplete'
  'macupdate · simulación'
    'macupdate · dry run'
  'Simulación'
    'Dry run'
  'finalizada: no se ha instalado ni borrado nada'
    'finished: nothing was installed or deleted'
  'Actualizado ahora (%s)'
    'Updated now (%s)'
  'Sin actualizaciones confirmadas'
    'No confirmed updates'
  'Nada que actualizar: todo estaba actualizado'
    'Nothing to update: everything was up to date'
  '%s disponible'
    '%s available'
  'Reinicia'
    'Restart'
  'Liberado'
    'Freed'
  'Disco libre'
    'Free disk'
  'Este mes'
    'This month'
  'Duración'
    'Duration'
  'otros procesos'
    'other processes'
  '(se conservan %s)'
    '(keeping %s)'
  'Resumen'
    'Summary'
  'nada que actualizar'
    'nothing to update'
  'Terminado con errores'
    'Finished with errors'
  'Terminado con avisos'
    'Finished with warnings'
  '(revisa arriba)'
    '(see above)'
  'Actualizaciones comprobadas sin limpieza'
    'Updates checked, no cleanup'
  'Sin limpieza'
    'No cleanup'
  'Todo actualizado y limpio'
    'Everything updated and clean'
)
# T "texto con %s" valores…: traduce y rellena
T() {
  local text=$1; shift
  (( ENGLISH )) && text=${EN[$text]:-$text}
  printf -- "$text" "$@"
}
[[ -x /usr/bin/timeout ]] || { echo "macupdate: /usr/bin/timeout is missing (it needs a newer macOS)"; exit 1; }

usage() {
  print -r -- "macupdate $VERSION"
  if (( ENGLISH )); then
    print -r -- "Usage: macupdate [--dry-run] [--no-cleanup] [--verbose] [--only list]
  --dry-run      check only: no sudo, nothing installed, nothing cleaned
  --no-cleanup   update without any cleanup or log rotation
  --verbose      show the output of every command and the timings
  --only list    only these components, separated by commas:
                 ${(j:, :)COMPONENTS}
Settings: $CONFIG_FILE
Dashboard: macupdate-tui"
  else
    print -r -- "Uso: macupdate [--dry-run] [--no-cleanup] [--verbose] [--only lista]
  --dry-run      consulta sin sudo, sin instalar y sin limpiar
  --no-cleanup   actualiza sin limpiezas ni rotación de logs
  --verbose      muestra la salida de cada comando y los tiempos
  --only lista   solo estos componentes, separados por comas:
                 ${(j:, :)COMPONENTS}
Configuración: $CONFIG_FILE
Panel: macupdate-tui"
  fi
}
while (( $# )); do
  case $1 in
    --dry-run) DRY=1; CLEAN=0 ;;
    --no-cleanup) CLEAN=0 ;;
    --verbose) VERBOSE=1 ;;
    --only) (( $# > 1 )) || { echo "$(T "Falta la lista de --only")"; exit 2; }; shift; ONLY+=(${(s:,:)1}) ;;
    --only=*) ONLY+=(${(s:,:)${1#--only=}}) ;;
    --help|-h) usage; exit 0 ;;
    *) echo "$(T "Opción desconocida: %s" "$1")"; exit 2 ;;
  esac
  shift
done
for c in $ONLY; do
  (( ${COMPONENTS[(Ie)$c]} )) || { echo "$(T "Componente desconocido en --only: %s (válidos: %s)" "$c" "${(j:, :)COMPONENTS}")"; exit 2; }
done
NO_MAS=0
want() { [[ $1 == mas ]] && (( NO_MAS )) && return 1; (( ! ${#ONLY} || ${ONLY[(Ie)$1]} )); }

(( EUID )) || { echo "$(T "No ejecutes macupdate como root")"; exit 1; }
(( DRY )) && export HOMEBREW_NO_AUTO_UPDATE=1 MAS_NO_AUTO_INDEX=1
LOG_DIR="$HOME/Library/Logs/macupdate"
LOG_FILE="$LOG_DIR/macupdate-$(date +%Y%m%d-%H%M%S).log"
HISTORY_FILE="$LOG_DIR/history.tsv"
FAILED=()     # "Componente: motivo" de los errores
WARNINGS=()   # "Componente: motivo" de los avisos
UPDATED=()    # "nombre  versión vieja → nueva" para el resumen
FREED=()      # "origen tamaño" liberado en cada limpieza
RESTART=()    # apps o sesiones que hay que reiniciar para usar la versión nueva
typeset -A BLOCK   # componentes con incidencias: bloquean solo su propia limpieza
OUT=""        # salida del último comando ejecutado con quiet()
SPIN_PID="" SPIN_MSG="" KEEPALIVE_PID="" SU_PID="" SU_TMP="" SUDO_USED=0
COMP=general LABEL=macupdate STEP_N=0 TOTAL=0 SECTION_START=$SECONDS
LAST_STEP="" START_STEP=$SECONDS MACOS_AVAIL=""

# Homebrew en modo no interactivo y sin mensajes de ayuda
export NONINTERACTIVE=1
export HOMEBREW_NO_ENV_HINTS=1
export HOMEBREW_NO_INSTALL_CLEANUP=1   # la limpieza se hace al final, una sola vez

# --- Terminal: colores, ancho y título ----------------------------------------
# Animaciones, colores y título solo con terminal (antes de redirigir a tee)
[[ -t 1 ]] && HAS_TTY=1 || HAS_TTY=0
COLS=80
if (( HAS_TTY )); then
  c=$(stty size < /dev/tty 2>/dev/null); c=${c##* }
  [[ $c == <-> ]] && (( c > 50 )) && COLS=$c
fi
(( COLS > 100 )) && COLS=100
if (( HAS_TTY )) && [[ -z ${NO_COLOR:-} ]]; then
  C_RESET=$'\e[0m' C_BOLD=$'\e[1m' C_DIM=$'\e[2m' C_RED=$'\e[31m' C_GREEN=$'\e[32m'
  C_YELLOW=$'\e[33m' C_BLUE=$'\e[34m' C_CYAN=$'\e[36m'
else
  C_RESET="" C_BOLD="" C_DIM="" C_RED="" C_GREEN="" C_YELLOW="" C_BLUE="" C_CYAN=""
fi
NAME_W=13 SUB_W=22

mkdir -p "$LOG_DIR" || exit 1
zmodload zsh/system || exit 1
: >> "$LOG_DIR/.lock" || exit 1
zsystem flock -t 0 -f lock_fd "$LOG_DIR/.lock" || { echo "$(T "No se pudo obtener el bloqueo de macupdate")"; exit 1; }
(( DRY )) && LOG_FILE=/dev/null
: >> "$LOG_FILE" || exit 1
exec > >(tee -a "$LOG_FILE") 2>&1

# --- Presentación -------------------------------------------------------------
# Título de la pestaña o ventana (OSC 2: Kitty y la mayoría de terminales)
set_title() { (( HAS_TTY )) && printf '\e]2;%s\a' "$1" > /dev/tty 2>/dev/null; return 0; }
repchar() { local s=""; repeat $2 s+=$1; print -rn -- "$s"; }
spaces() { local n=$1; (( n < 0 )) && n=0; printf '%*s' $n ''; }
# "1 app" / "2 apps": plural n singular plural
plural() { (( $1 == 1 )) && print -rn -- "$1 $(T "$2")" || print -rn -- "$1 $(T "$3")"; }
# Texto visible, sin códigos de color, para medir anchos
vis() { setopt localoptions extendedglob; print -r -- "${1//$'\e'\[[0-9;]#m/}"; }
progress_bar() {
  (( TOTAL )) || return 0
  local f=$(( STEP_N * 10 / TOTAL ))
  print -rn -- "$(repchar ▰ $f)$(repchar ▱ $((10 - f))) $STEP_N/$TOTAL"
}

timing() {
  [[ -n $LAST_STEP ]] || return 0
  local msg="$LAST_STEP — $((SECONDS - START_STEP)) s"
  print -r -- "$msg" >> "$LOG_FILE"
  (( VERBOSE )) && print -r -- "${C_DIM}$msg${C_RESET}"
  return 0
}
# Empieza un componente: cuenta para el progreso y fija dónde se apuntan sus incidencias
section() {
  timing
  COMP=$1 LABEL=$2 SECTION_START=$SECONDS LAST_STEP=$2 START_STEP=$SECONDS
  (( STEP_N++ ))
  set_title "macupdate $(progress_bar) · $LABEL"
}
elapsed() { print -r -- $(( SECONDS - SECTION_START )); }

# Línea de componente: icono, nombre, detalle y tiempo alineado a la derecha
row() {
  local icon=$1 color=$2 name=$3 detail=$4 secs=${5:-} tail="" left vl
  [[ -n $secs ]] && tail="$secs s"
  left="$icon ${(r:NAME_W:)name} $detail"; vl=$(vis "$left")
  print -r -- "${color}${icon}${C_RESET} ${C_BOLD}${(r:NAME_W:)name}${C_RESET} ${detail}${tail:+$(spaces $(( COLS - ${#vl} - ${#tail} > 0 ? COLS - ${#vl} - ${#tail} : 1 )))${C_DIM}${tail}${C_RESET}}"
}
# Sublínea (un paquete o una app dentro de un componente)
sub() {
  local icon=$1 color=$2 name=$3 detail=$4 secs=${5:-} tail="" left vl
  [[ -n $secs ]] && tail="$secs s"
  left="   $icon ${(r:SUB_W:)name} $detail"; vl=$(vis "$left")
  print -r -- "   ${color}${icon}${C_RESET} ${(r:SUB_W:)name} ${detail}${tail:+$(spaces $(( COLS - ${#vl} - ${#tail} > 0 ? COLS - ${#vl} - ${#tail} : 1 )))${C_DIM}${tail}${C_RESET}}"
}
info() { print -r -- "   ${C_DIM}$1${C_RESET}"; }
# Incidencias: se apuntan al componente actual, que deja de limpiarse
register() {
  BLOCK[$COMP]=1
  if [[ $1 == f ]]; then FAILED+=("$LABEL: $2"); else WARNINGS+=("$LABEL: $2"); fi
}
ok()       { row "✔" "$C_GREEN" "$LABEL" "$1" "$(elapsed)"; }
warn()     { row "⚠" "$C_YELLOW" "$LABEL" "$1"; register w "$1"; }
fail()     { row "✘" "$C_RED" "$LABEL" "$1"; register f "$1"; }
todo_row() { row "↻" "$C_CYAN" "$LABEL" "$1"; }
skipped()  { row "⏭" "$C_DIM" "$LABEL" "$1"; }
sub_warn() { sub "⚠" "$C_YELLOW" "$1" "$2"; register w "$1 — $2"; }
sub_fail() { sub "✘" "$C_RED" "$1" "$2"; register f "$1 — $2"; }
# Versión antigua atenuada y nueva en verde
fmt_ver() { print -r -- "${C_DIM}$1${C_RESET} → ${C_GREEN}$2${C_RESET}"; }
# "nombre  1.0 → 1.1" con colores
fmt_item() {
  local name=${1%%  *} vers=${1#*  }
  [[ $vers == *' → '* ]] || { print -r -- "$1"; return; }
  print -r -- "$name  $(fmt_ver "${vers% → *}" "${vers##* → }")"
}
# Últimas líneas de $OUT, para ver por qué ha fallado algo sin abrir el log
show_tail() {
  print -r -- "$OUT" | grep -v '^[[:space:]]*$' | tail -n 15 | sed "s/^/   ${C_DIM}│${C_RESET} /"
}

# Spinner con contexto en la terminal (no en el log): progreso global,
# componente, qué se está haciendo y cuánto lleva
spin_start() {
  (( HAS_TTY )) || return 0
  spin_stop
  local msg=${1:-$(T "trabajando")}
  {
    trap - EXIT   # que el subshell no herede el trap de salida
    local frames='⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏' i=0 t0=$SECONDS bar max=$(( ${COLS:-80} - 36 ))
    (( max < 12 )) && max=12
    (( ${#msg} > max )) && msg="${msg[1,max-1]}…"
    bar=$(progress_bar 2>/dev/null)
    sleep 0.2
    while :; do
      printf '\r\e[K   %s %s%s%s %s %s… %s%ds%s' "${frames:$((i++ % 10)):1}" \
        "${C_DIM:-}" "$bar" "${C_RESET:-}" "${LABEL:-}" "$msg" "${C_DIM:-}" $(( SECONDS - t0 )) "${C_RESET:-}"
      sleep 0.1
    done
  } > /dev/tty 2>/dev/null &
  SPIN_PID=$!
}
spin_stop() {
  [[ -n ${SPIN_PID:-} ]] || return 0
  kill $SPIN_PID 2>/dev/null; wait $SPIN_PID 2>/dev/null
  SPIN_PID=""
  printf '\r\033[K' > /dev/tty 2>/dev/null
  return 0
}

# --- Ejecución con tiempo máximo ----------------------------------------------
# Solo se repiten consultas y actualización de índices, nunca instalaciones o borrados.
bounded() {
  local limit=$UPDATE_LIMIT rc attempt tmp result
  if [[ $1 == mas_upgrade || $1 == retry_codex_daemon ]]; then "$@"; return; fi
  case "$1 ${2:-}" in
    'brew outdated'|'brew list'|'brew info'|'mas outdated'|'mas list'|'npm view'|'brew update')
      [[ "$2" == update ]] || limit=$QUERY_LIMIT
      tmp=$(mktemp) || return 1
      for attempt in 1 2; do
        result=$(/usr/bin/timeout -k 10 "$limit" "$@" 2>"$tmp"); rc=$?
        cat "$tmp" >&2
        (( rc && attempt == 1 )) && grep -Eiq 'timed out|could not resolve|connection reset|no route to host|EAI_AGAIN|ETIMEDOUT' "$tmp" || break
        echo "$(T "Reintentando %s" "$*")" >&2
        sleep 2
      done
      print -r -- "$result"
      rm -f "$tmp"
      [[ -n ${IN_QUIET:-} ]] || log_query $rc "$result" "$@"
      return $rc ;;
    'claude --bare')
      # Con TTY, el actualizador falla sin salida en un grupo separado.
      if [[ ${3:-} == update ]]; then
        /usr/bin/timeout -f -k 10 "$limit" "$@"
        return $?
      fi ;;
    'sudo -n') [[ ${3:-} == true ]] && limit=$QUERY_LIMIT ;;
    *' --version'|tmutil*|diskutil*|lsof*|'npm config') limit=$QUERY_LIMIT ;;
  esac
  # Otras consultas: se captura la salida para dejarla en el log
  case "$1 ${2:-}" in
    'tmutil listlocalsnapshotdates'|'tmutil status'|'lsof '*|*' --version')
      if [[ -z ${IN_QUIET:-} ]]; then
        result=$(/usr/bin/timeout -k 10 "$limit" "$@"); rc=$?
        [[ -n $result ]] && print -r -- "$result"
        log_query $rc "$result" "$@"
        return $rc
      fi ;;
  esac
  /usr/bin/timeout -k 10 "$limit" "$@"
}
# Deja en el log cada consulta: comando, código y salida (si es corta)
log_query() {
  local rc=$1 out=$2 n=0; shift 2
  local -a lines
  [[ -n $out ]] && { lines=("${(@f)out}"); n=${#lines}; }
  {
    print -r -- "$(T "--- consulta: %s (código %s) ---" "$*" "$rc")"
    if (( n == 0 )); then print -r -- "$(T "(sin salida)")"
    elif (( n > 40 || ${#out} > 4000 )); then print -r -- "$(T "(%s líneas, %s caracteres: no se guardan)" "$n" "${#out}")"
    else print -r -- "$out"; fi
  } >> "$LOG_FILE"
}

# Ejecuta un comando con spinner. La salida completa va solo al log y queda en $OUT.
# El texto del spinner sale de $SPIN_MSG (o del propio comando).
quiet() {
  spin_start "${SPIN_MSG:-$*}"; SPIN_MSG=""
  OUT=$(IN_QUIET=1 bounded "$@" 2>&1); local rc=$?   # quiet ya lo deja en el log
  (( rc == 124 )) && OUT+=$'\n'$(T "Tiempo máximo agotado")
  spin_stop
  (( VERBOSE )) && print -r -- "$OUT"
  print -r -- "$(T "--- salida de: %s (código %s) ---" "$*" "$rc")"$'\n'"$OUT" >> "$LOG_FILE"
  return $rc
}

# --- Espacio en disco ---------------------------------------------------------
apfs_free_bytes() {
  bounded diskutil info -plist /System/Volumes/Data 2>/dev/null | plutil -extract APFSContainerFree raw -o - - 2>/dev/null
}
# Bytes → "512K" / "174M" / "1,2G" (como du -h)
# Igual, pero siempre con un decimal (para comparar dos medidas parecidas)
human_bytes_1d() {
  LC_ALL=$AWK_LOCALE awk -v b="$1" 'BEGIN { split("B K M G T", u); i = 1
    while (b >= 1024 && i < 5) { b /= 1024; i++ }
    printf (i == 1) ? "%.0f%s" : "%.1f%s", b, u[i] }'
}
human_bytes() {
  LC_ALL=$AWK_LOCALE awk -v b="$1" 'BEGIN { split("B K M G T", u); i = 1
    while (b >= 1024 && i < 5) { b /= 1024; i++ }
    printf (i == 1 || b >= 10) ? "%.0f%s" : "%.1f%s", b, u[i] }'
}
# APFS libera el espacio de forma diferida: se lee cada segundo hasta que dos
# lecturas seguidas difieren menos de 1 MiB (máximo 10 s).
apfs_free_settled() {
  local prev cur i
  prev=$(apfs_free_bytes)
  for i in {1..10}; do
    sleep 1; cur=$(apfs_free_bytes)
    [[ -n $prev && -n $cur ]] && (( cur - prev < 1048576 && prev - cur < 1048576 )) && break
    prev=$cur
  done
  print -r -- "$cur"
}

# --- Salida -------------------------------------------------------------------
on_exit() {
  spin_stop
  [[ -n $KEEPALIVE_PID ]] && kill $KEEPALIVE_PID 2>/dev/null
  [[ -n $SU_PID ]] && kill $SU_PID 2>/dev/null
  [[ -n $SU_TMP ]] && rm -f -- "$SU_TMP" "$SU_TMP.rc"
  (( SUDO_USED )) && sudo -k
  return 0
}
trap on_exit EXIT

# --- Comprobaciones previas ---------------------------------------------------
want brew && { command -v brew >/dev/null || { echo "$(T "Falta '%s' en el PATH." "brew")"; exit 1; }; }
if want mas && ! command -v mas >/dev/null; then
  if (( ${#ONLY} )); then echo "$(T "Falta '%s' en el PATH." "mas")"; exit 1; fi
  NO_MAS=1   # sin mas se actualiza todo lo demás
fi

# Pasos que cuentan para el progreso
(( TOTAL = 0 ))
for c in brew mas claude codex macos; do want $c && (( TOTAL++ )); done
{ want brew || want mas; } && (( TOTAL++ ))                               # verificación
(( CLEAN )) && { want brew || want claude || want codex || want podcasts || want dev; } && (( TOTAL++ )) # limpieza
(( CLEAN )) && want tm && (( TOTAL++ ))                                   # Time Machine

print -r -- "${C_BOLD} macupdate ${VERSION}${C_RESET} — $(date "$DATE_FMT")${ONLY:+ ${C_DIM}$(T "(solo: %s)" "${(j:, :)ONLY}")${C_RESET}}"
set_title "$(T "macupdate · iniciando")"
FREE_START=$(apfs_free_bytes)
print -r -- "$(T "Espacio libre APFS al empezar: %s bytes" "${FREE_START:-?}")" >> "$LOG_FILE"

# Comprobación de macOS en segundo plano: tarda unos segundos y no depende del resto
if want macos && command -v softwareupdate >/dev/null; then
  if SU_TMP=$(mktemp); then
    {
      trap - EXIT
      /usr/bin/timeout -k 10 180 softwareupdate -l > "$SU_TMP" 2>&1
      print -r -- $? > "$SU_TMP.rc"
    } &
    SU_PID=$!
  fi
fi

# --- Credenciales sudo (una sola vez) -----------------------------------------
# Se necesitan para App Store, Time Machine y casks con instalador.
if (( DRY )); then
  info "$(T "Simulación con índices locales: sin sudo, sin instalaciones y sin limpieza")"
elif want brew || want mas || { (( CLEAN )) && want tm; }; then
  print -r -- "${C_DIM}   $(T "Autoriza con tu contraseña, Touch ID o Apple Watch…")${C_RESET}"
  sudo -v || exit 1
  SUDO_USED=1
  row "✔" "$C_GREEN" "$(T "Permisos")" "$(T "autorizados para toda la ejecución")"
  ( trap - EXIT; while kill -0 $$; do bounded sudo -n true || exit 1; sleep 50; done ) 2>>"$LOG_FILE" &
  KEEPALIVE_PID=$!
fi
# Si se pierde la autorización, solo se bloquea lo que necesita sudo
check_ticket() {
  local COMP=global LABEL=$(T "Permisos")
  if [[ -z $KEEPALIVE_PID ]] || ! kill -0 "$KEEPALIVE_PID" 2>/dev/null || ! bounded sudo -n true; then
    fail "$(T "no se pudo mantener la autorización de administrador")"
    return 1
  fi
}
# Componentes cuya limpieza queda bloqueada por una incidencia
blocked() { (( ${+BLOCK[$1]} )); }

# --- Homebrew -----------------------------------------------------------------
# "foo (1.0) < 1.1" / "foo (1.0) != 1.1"  →  "foo  1.0 → 1.1"
pretty_brew() { sed -E 's/ \((.*)\) (<|!=) /  \1 → /'; }
# Escapa una ruta para usarla en una expresión regular de pgrep
re_escape() { sed 's/[][\.*^$+?(){}|]/\\&/g' <<< "$1"; }
running_pids() { pgrep -f -- "$(re_escape "$1")/Contents/MacOS/" 2>/dev/null; }
# Rutas de las .app que instala un cask (para avisar si siguen abiertas)
cask_apps() {
  local json entry app target
  json=$(bounded brew info --cask --json=v2 "$1" 2>>"$LOG_FILE") || return 0
  for entry in ${(f)"$(grep -oE '"app":\[[^]]*\](,"target":"[^"]*")?' <<< "$json")"}; do
    target=$(sed -nE 's/.*"target":"([^"]*)".*/\1/p' <<< "$entry"); target=${target//\\\//\/}
    app=$(sed -nE 's/^"app":\["([^"]+)".*/\1/p' <<< "$entry")
    [[ -n $target ]] || target="/Applications/$app"
    [[ -n $app ]] && print -r -- "$target"
  done
  for entry in $PKG_APPS; do [[ ${entry%%:*} == $1 ]] && print -r -- "${entry#*:}"; done
}

# --- Apps abiertas durante la actualización ------------------------------------
# Tipo de app: UIElement (solo barra de menús) o Foreground (ventana y Dock).
# Manda lo que declara su Info.plist: una app de barra pasa a Foreground mientras
# tiene una ventana abierta (pasa con algunas tras actualizarse). Si no
# declara nada, se usa el tipo en ejecución según LaunchServices (apps que
# ocultan su icono del Dock por ajuste).
app_kind() {
  local app=$1 pid=$2 asn kind="" plist=$1/Contents/Info.plist
  if [[ $(plutil -extract LSUIElement raw -o - "$plist" 2>/dev/null) == true ||
        $(plutil -extract LSBackgroundOnly raw -o - "$plist" 2>/dev/null) == true ]]; then
    print -r -- UIElement; return
  fi
  asn=$(lsappinfo find "pid=$pid" 2>/dev/null)
  [[ -n $asn ]] && kind=$(lsappinfo info -only ApplicationType "$asn" 2>/dev/null |
    sed -nE 's/.*type="([^"]+)".*/\1/p' | head -1)
  [[ $kind == UIElement || $kind == BackgroundOnly ]] || kind=Foreground
  print -r -- "$kind"
}
# Pregunta s/N en la terminal. Sin terminal, la respuesta es no.
ask_yes() {
  local ans
  (( HAS_TTY )) && { : < /dev/tty; } 2>/dev/null || return 1
  print -rn -- "   ${C_YELLOW}?${C_RESET} $1 $(T "[s/N]") " > /dev/tty
  read -r ans < /dev/tty || return 1
  [[ $ans == [sSyY]* ]]
}
# Cierra una app como «Salir» y espera a que terminen sus procesos
quit_app() {
  local app=$1 id
  id=$(plutil -extract CFBundleIdentifier raw -o - "$app/Contents/Info.plist" 2>/dev/null)
  if [[ -n $id ]]; then /usr/bin/timeout 30 osascript -e "quit app id \"$id\"" >>"$LOG_FILE" 2>&1
  else /usr/bin/timeout 30 osascript -e "quit app \"${${app:t}%.app}\"" >>"$LOG_FILE" 2>&1; fi
  for _ in {1..$(( QUIT_WAIT * 2 ))}; do
    [[ -z $(running_pids "$app") ]] && return 0
    sleep 0.5
  done
  return 1
}
# Antes de actualizar un cask: las apps de primer plano se cierran solo si dices
# que sí (si no, se salta); las de la barra de menús se cierran sin preguntar.
# Deja en REOPEN las que hay que volver a abrir. Devuelve 1 si hay que saltarlo.
REOPEN=()
close_for_upgrade() {
  local name=$1 app pid kind; shift
  REOPEN=()
  for app in "$@"; do
    pid=$(running_pids "$app" | head -n 1)
    [[ -n $pid ]] || continue
    kind=$(app_kind "$app" "$pid")
    if [[ $kind == Foreground ]]; then
      if ! ask_yes "$(T "%s está abierta: guarda tus datos. ¿La cierro y actualizo %s?" "${${app:t}%.app}" "$name")"; then
        sub_warn "$name" "$(T "omitida: %s está abierta" "${${app:t}%.app}")"
        return 1
      fi
    fi
    if ! quit_app "$app"; then
      sub_warn "$name" "$(T "omitida: %s no se ha cerrado" "${${app:t}%.app}")"
      return 1
    fi
    print -r -- "$(T "cerrada para actualizar: %s (%s)" "$app" "$kind")" >> "$LOG_FILE"
    REOPEN+=("$kind:$app")
  done
  return 0
}
# Vuelve a abrir las apps cerradas, en segundo plano (sin quitar el foco):
# las de barra quedan solo con su icono, como al iniciar sesión.
reopen_apps() {
  local entry kind app
  for entry in "$@"; do
    kind=${entry%%:*} app=${entry#*:}
    [[ -n $(running_pids "$app") ]] && continue   # algunos instaladores la relanzan
    [[ -d $app ]] || continue
    /usr/bin/timeout 30 open -g "$app" >>"$LOG_FILE" 2>&1
    for _ in {1..20}; do [[ -n $(running_pids "$app") ]] && break; sleep 0.5; done
    if [[ -n $(running_pids "$app") && $kind == UIElement ]]; then
      sub "↺" "$C_GREEN" "${${app:t}%.app}" "$(T "cargada de nuevo en la barra de menús")"
    elif [[ -n $(running_pids "$app") ]]; then
      sub "↺" "$C_GREEN" "${${app:t}%.app}" "$(T "reabierta")"
    else
      sub_warn "${${app:t}%.app}" "$(T "no se pudo reabrir (ábrela a mano)")"
    fi
  done
}
# Cierra las apps que estaban cerradas antes de actualizar y que ha abierto el
# instalador (lo hacen algunos .pkg), para dejarlas como estaban.
# Los .pkg pueden abrirla un poco después de terminar: se espera unos segundos.
LAUNCH_WAIT=5
close_launched() {
  local name=$1 app; shift
  local -a left=("$@")
  is_pkg_cask "$name" && for _ in {1..$(( LAUNCH_WAIT * 2 ))}; do
    for app in $left; do [[ -n $(running_pids "$app") ]] && break 2; done
    sleep 0.5
  done
  for app in $left; do
    [[ -n $(running_pids "$app") ]] || continue
    print -r -- "$(T "abierta por el instalador, se cierra: %s" "$app")" >> "$LOG_FILE"
    if quit_app "$app"; then
      sub "⏹" "$C_DIM" "${${app:t}%.app}" "$(T "cerrada (la abrió el instalador)")"
    else
      sub_warn "${${app:t}%.app}" "$(T "la abrió el instalador y no se ha cerrado")"
    fi
  done
}
is_pkg_cask() {
  local entry
  for entry in $PKG_APPS; do [[ ${entry%%:*} == $1 ]] && return 0; done
  return 1
}

BREW_ITEMS=() BREW_QFAIL=() GREEDY_INSTALLED=() BREW_MANUAL=() BREW_SEEN=()
is_manual() { (( ${MANUAL_CASKS[(Ie)$1]} )); }
# Quita de una lista "nombre  vieja → nueva" los casks de instalador manual
drop_manual() {
  local l
  while IFS= read -r l; do is_manual "${l%%  *}" || print -r -- "$l"; done
}
# Consulta pendientes y los guarda como "opciones|nombre  vieja → nueva".
# Los casks de MANUAL_CASKS no se actualizan: solo se avisa (BREW_MANUAL).
# Un cask puede salir en la consulta normal y en la greedy: solo cuenta la primera
# (BREW_SEEN guarda "tipo nombre", porque fórmula y cask pueden llamarse igual).
brew_query() {
  local what=$1; shift
  local pending rc line key flags=${(j: :)${(M)@:#--*}}
  spin_start "brew outdated $flags"
  pending=$(bounded brew outdated --verbose "$@" 2>>"$LOG_FILE"); rc=$?
  spin_stop
  # Con nombres explícitos, brew outdated devuelve 1 si alguno está pendiente:
  # solo es un error si además no ha listado nada
  if (( rc != 0 )) && ! [[ $rc == 1 && -n $pending && $# -gt 2 ]]; then
    BREW_QFAIL+=("$what"); return 1
  fi
  [[ -n $pending ]] || return 0
  for line in "${(@f)$(print -r -- "$pending" | pretty_brew)}"; do
    [[ -n $line ]] || continue
    key="$1 ${line%%  *}"
    (( ${BREW_SEEN[(Ie)$key]} )) && continue
    BREW_SEEN+=("$key")
    if is_manual "${line%%  *}"; then BREW_MANUAL+=("$line")
    else BREW_ITEMS+=("$flags|$line"); fi
  done
}

# Actualiza un paquete y confirma la versión instalada
brew_upgrade_item() {
  local flags=${1%%|*} line=${1#*|}
  local name=${line%%  *} vers=${line#*  } type=${flags%% *} t0=$SECONDS
  local old=${vers% → *} new=${vers##* → } versions app pid rc
  local -a apps=() pids=() reopen=() closed=()
  if [[ $type == --cask ]]; then
    apps=(${(f)"$(cask_apps "$name")"})
    close_for_upgrade "$name" $apps || return 1
    reopen=($REOPEN)
    # Las que no estaban abiertas deben seguir cerradas al terminar
    for app in $apps; do (( ${reopen[(I)*:${(b)app}]} )) || closed+=("$app"); done
    for app in $apps; do pids+=(${(f)"$(running_pids "$app")"}); done
  fi
  SPIN_MSG="brew upgrade $name ($old → $new)"
  quiet brew upgrade ${=flags} "$name"; rc=$?
  if (( rc == 0 )); then
    versions=$(bounded brew list "$type" --versions "$name" 2>>"$LOG_FILE") || versions=""
    if [[ -n $versions && " $versions " == *" $new "* ]]; then
      sub "✔" "$C_GREEN" "$name" "$(fmt_ver "$old" "$new")" $(( SECONDS - t0 ))
      UPDATED+=("$line")
      # Si el proceso de antes sigue vivo, está usando la versión vieja
      for pid in $pids; do
        kill -0 "$pid" 2>/dev/null && { RESTART+=("${${apps[1]:t}%.app}"); break; }
      done
      rc=0
    else
      sub_warn "$name" "$(T "versión sin confirmar (instalado: %s)" "${versions:-?}")"; rc=1
    fi
  else
    sub_fail "$name" "$(T "no se pudo actualizar")"; show_tail; rc=1
  fi
  # Cada app vuelve a su estado de antes, aunque haya fallado: las que estaban
  # abiertas se reabren y las que estaban cerradas se cierran si se han abierto
  (( ${#closed} )) && close_launched "$name" $closed
  (( ${#reopen} )) && reopen_apps $reopen
  return $rc
}

# Apps de la barra de menús que el cask cierra al actualizarse y no vuelven solas.
# Se relanzan solo si se han actualizado en esta ejecución. Se arranca su agente,
# no la app principal, que abriría su ventana.
# El cask, al actualizar, ejecuta su `uninstall launchctl:` y descarga el servicio
# de launchd (sigue activo en BTM y vuelve al iniciar sesión). Por eso:
#   1) kickstart, si el servicio sigue cargado;
#   2) si no, se abre la app del agente (LSUIElement: solo icono en la barra).
#      `launchctl bootstrap` no sirve: el plist usa BundleProgram (SMAppService).
# Formato: cask:etiqueta-launchd:ruta-app-del-agente
relaunch_menubar_apps() {
  local COMP=relaunch entry cask rest label app
  for entry in $RELAUNCH_CASKS; do
    cask=${entry%%:*} rest=${entry#*:}
    label=${rest%%:*} app=${rest#*:}
    (( ${UPDATED[(I)$cask  *]} )) || continue
    pgrep -qf -- "$app/" && continue
    bounded launchctl kickstart "gui/$UID/$label" 2>>"$LOG_FILE" || bounded open -g "$app" 2>>"$LOG_FILE"
    for _ in {1..20}; do pgrep -qf -- "$app/" && break; sleep 0.5; done
    if pgrep -qf -- "$app/"; then
      sub "↺" "$C_GREEN" "$cask" "$(T "relanzada en la barra de menús")"
    else
      sub_warn "$cask" "$(T "no se pudo relanzar (ábrela a mano)")"
    fi
  done
}

if want brew; then
  section brew "Homebrew"
  if (( ! DRY )); then
    SPIN_MSG="brew update"
    quiet brew update || { fail "$(T "no se pudieron actualizar los índices")"; show_tail; }
  fi
  brew_query "$(T "fórmulas")" --formula
  brew_query "casks" --cask
  # Casks con auto_updates que se quieren actualizar igualmente desde Homebrew
  # (sin --greedy global, para no tocar las apps que se actualizan solas).
  # Solo se consultan los que estén instalados: brew falla con un cask ausente.
  if installed=$(bounded brew list --cask -1 2>>"$LOG_FILE"); then
    INSTALLED_CASKS=("${(@f)installed}")
    GREEDY_INSTALLED=(${GREEDY_CASKS:*INSTALLED_CASKS})
    (( ${#GREEDY_INSTALLED} )) && brew_query "casks CLI" --cask --greedy-auto-updates "${GREEDY_INSTALLED[@]}"
  else
    BREW_QFAIL+=("$(T "casks instalados")")
  fi
  (( ${#BREW_QFAIL} )) && fail "$(T "no se pudo consultar: %s" "${(j:, :)BREW_QFAIL}")"
  # Instalador manual: Homebrew solo descargaría el .pkg, así que solo se avisa
  for line in "${BREW_MANUAL[@]}"; do
    vers=${line#*  }
    sub_warn "${line%%  *}" "$(fmt_ver "${vers% → *}" "${vers##* → }") · $(T "instálala a mano")"
  done

  if (( ! ${#BREW_ITEMS} )); then
    (( ${#BREW_QFAIL} || ${#BREW_MANUAL} )) || ok "$(T "al día · fórmulas, casks y CLI")"
  elif (( DRY )); then
    todo_row "$(plural ${#BREW_ITEMS} pendiente pendientes) $(T "(simulación, no se instalan)")"
    for item in "${BREW_ITEMS[@]}"; do
      line=${item#*|}; vers=${line#*  }
      sub "•" "$C_DIM" "${line%%  *}" "$(fmt_ver "${vers% → *}" "${vers##* → }")"
    done
  else
    todo_row "$(plural ${#BREW_ITEMS} pendiente pendientes)"
    n_ok=0
    for item in "${BREW_ITEMS[@]}"; do brew_upgrade_item "$item" && (( n_ok++ )); done
    relaunch_menubar_apps
    if (( n_ok == ${#BREW_ITEMS} )); then
      ok "$(plural $n_ok actualizado actualizados)"
    else
      row "⚠" "$C_YELLOW" "$LABEL" "$(T "%s de %s actualizados" "$n_ok" "${#BREW_ITEMS}")"
    fi
  fi
fi

# --- App Store ----------------------------------------------------------------
# Como root, mas no ve el índice de Spotlight del usuario y avisa por cada app
# aunque sí esté indexada. Se filtra solo ese aviso; pipefail conserva el
# código de salida de mas (el `|| true` evita que grep sin salida cuente como fallo).
MAS_NOISE='not indexed in Spotlight|Indexing now; will likely complete|MAS_NO_AUTO_INDEX|^[[:space:]]*$'
mas_filter() { grep --line-buffered -vE "$MAS_NOISE" || true; }
mas_upgrade() { bounded sudo -n mas upgrade "$@" 2>&1 | mas_filter; }
mas_pending() { bounded mas outdated 2>>"$LOG_FILE" | mas_filter; }
# Versión de la app que mas acaba de instalar, leída de su Info.plist. La ruta sale
# de la salida de mas ("==> Updated X (1.0) in /ruta/X.app"), guardada en $OUT.
mas_installed_version() {
  local app
  app=$(sed -nE 's/.*==> Updated .* in (\/.*\.app)[[:space:]]*$/\1/p' <<< "$OUT" | tail -n 1)
  [[ -n $app ]] || return 1
  plutil -extract CFBundleShortVersionString raw -o - "$app/Contents/Info.plist" 2>/dev/null
}
# "497799835 Xcode (15.0 -> 15.1)"  →  "Xcode  15.0 → 15.1"
pretty_mas() { sed -E 's/^[[:space:]]*[0-9]+[[:space:]]+//; s/ \((.*) -> (.*)\)$/  \1 → \2/'; }

if (( NO_MAS )); then
  row "⏭" "$C_DIM" "App Store" "$(T "falta mas, se omite: brew install mas")"
fi
if want mas; then
  section mas "App Store"
  spin_start "mas outdated"
  MAS_RAW=$(mas_pending); mas_rc=$?
  spin_stop
  if (( mas_rc )); then
    fail "$(T "no se pudo consultar qué hay pendiente")"
  elif [[ -z $MAS_RAW ]]; then
    ok "$(T "al día")"
  else
    mas_rows=("${(@f)MAS_RAW}")
    if (( DRY )); then
      todo_row "$(plural ${#mas_rows} pendiente pendientes) $(T "(simulación, no se instalan)")"
      for r in $mas_rows; do
        p=$(pretty_mas <<< "$r"); vers=${p#*  }
        sub "•" "$C_DIM" "${p%%  *}" "$(fmt_ver "${vers% → *}" "${vers##* → }")"
      done
    else
      todo_row "$(plural ${#mas_rows} pendiente pendientes)"
      n_ok=0
      if check_ticket; then
        for r in $mas_rows; do
          id=$(awk '{print $1}' <<< "$r"); p=$(pretty_mas <<< "$r")
          app_name=${p%%  *} vers=${p#*  } target=${r##* -> }; target=${target%)}
          t0=$SECONDS
          SPIN_MSG="mas upgrade $app_name"
          if quiet mas_upgrade "$id"; then
            apps=$(bounded mas list 2>>"$LOG_FILE") || apps=""
            # mas list depende de Spotlight y puede no ver aún la app recién instalada
            if awk -v id="$id" -v ver="($target)" '$1==id && $NF==ver {seen=1} END{exit !seen}' <<< "$apps" ||
               [[ "$(mas_installed_version)" == "$target" ]]; then
              sub "✔" "$C_GREEN" "$app_name" "$(fmt_ver "${vers% → *}" "${vers##* → }")" $(( SECONDS - t0 ))
              UPDATED+=("$p"); (( n_ok++ ))
            else
              sub_warn "$app_name" "$(T "versión sin confirmar")"
            fi
          else
            sub_fail "$app_name" "$(T "no se pudo actualizar")"; show_tail
          fi
        done
      fi
      if (( n_ok == ${#mas_rows} )); then ok "$(plural $n_ok actualizada actualizadas)"
      else row "⚠" "$C_YELLOW" "$LABEL" "$(T "%s de %s actualizadas" "$n_ok" "${#mas_rows}")"; fi
    fi
  fi
fi

# --- CLIs de IA ---------------------------------------------------------------
# Ninguna la gestiona Homebrew (claude: instalador nativo; codex: npm global),
# así que se actualizan con su propio comando. Son opcionales: si faltan, se omiten.
cli_version() { bounded "$1" --version 2>/dev/null | grep -oE '[0-9]+(\.[0-9]+)+' | head -n 1; }

retry_codex_daemon() { sleep 10; bounded codex app-server daemon update; }

# Binario del servidor en segundo plano de Codex: su versión es la fuente real
# para saber si el reintento ha cambiado algo o ya estaba al día.
CODEX_DAEMON_BIN="$HOME/.codex/packages/app-server-daemon/current/bin/codex"
codex_daemon_version() { [[ -x $CODEX_DAEMON_BIN ]] && cli_version "$CODEX_DAEMON_BIN"; }

# Motivo de un fallo de Codex, tal cual: el último eslabón de "Caused by"
# (p. ej. "No route to host (os error 65)"); si no lo hay, la última línea.
codex_error_cause() {
  local cause
  cause=$(print -r -- "$OUT" | sed -nE 's/^[[:space:]]+[0-9]+: //p' | tail -n 1)
  [[ -n $cause ]] || cause=$(print -r -- "$OUT" | grep -v '^[[:space:]]*$' | tail -n 1)
  print -r -- "$cause"
}

if want claude; then
  section claude "claude"
  if ! command -v claude >/dev/null; then
    skipped "$(T "no está instalado")"
  else
    before=$(cli_version claude)
    if (( DRY )); then
      row "○" "$C_DIM" "$LABEL" "$(T "%s (simulación: sin consultar el actualizador)" "${before:-?}")"
    else
      # --bare: sin hooks. Si no, `claude update` dispara el hook SessionEnd
      # y aparece "Hook cancelled" al cerrarse el proceso.
      SPIN_MSG="claude --bare update"
      if quiet claude --bare update; then
        after=$(cli_version claude)
        if [[ -z $after || -z $before ]]; then
          warn "$(T "versión sin confirmar")"
        elif [[ $before == $after ]]; then
          ok "$after · $(T "al día")"
        else
          ok "$(fmt_ver "$before" "$after")"
          UPDATED+=("claude  $before → $after"); RESTART+=("$(T "sesiones de %s" "claude")")
        fi
      else
        fail "$(T "no se pudo actualizar")"; show_tail
      fi
    fi
  fi
fi

# Codex: `codex update` reinstalaría siempre el paquete npm (~174 MB que acaban
# en la caché) e intentaría el servidor en segundo plano. Solo se ejecuta si npm
# tiene una versión nueva; el servidor solo se toca si no coincide con el CLI.
if want codex; then
  section codex "codex"
  if ! command -v codex >/dev/null; then
    skipped "$(T "no está instalado")"
  else
    before=$(cli_version codex)
    if (( DRY )); then
      row "○" "$C_DIM" "$LABEL" "$(T "%s (simulación: sin consultar el actualizador)" "${before:-?}")"
    else
      cx_warns=() srv="" cli_part=""
      spin_start "npm view @openai/codex version"
      latest=$(bounded npm view @openai/codex version 2>>"$LOG_FILE")
      spin_stop
      if [[ -n $before && $latest == $before ]]; then
        cli_part="$before · $(T "al día")"
        d=$(codex_daemon_version)
        if [[ ! -x $CODEX_DAEMON_BIN ]]; then
          srv=""   # sin servidor instalado: no hay nada que actualizar
        elif [[ $d == $before ]]; then
          srv="$(T "servidor al día")"
        else
          SPIN_MSG="codex app-server daemon update"
          if quiet codex app-server daemon update; then
            d2=$(codex_daemon_version)
            if [[ $d2 != $before ]]; then
              cx_warns+=("$(T "servidor sin confirmar (instalado %s, CLI %s)" "${d2:-?}" "$before")")
            elif [[ $d2 != $d ]]; then
              srv="$(T "servidor") $(fmt_ver "${d:-$(T "no instalado")}" "$d2")"
              UPDATED+=("$(T "codex (servidor)")  ${d:-$(T "no instalado")} → $d2")
            else
              srv="$(T "servidor al día")"
            fi
          else
            cx_warns+=("$(T "servidor sin actualizar (instalado: %s): %s; reinténtalo con: codex app-server daemon update" "${d:-–}" "$(codex_error_cause)")")
          fi
        fi
      else
        d_before=$(codex_daemon_version)
        SPIN_MSG="codex update${latest:+ (→ $latest)}"
        quiet codex update; rc=$?
        # `codex update` actualiza el paquete npm y luego el servidor en segundo
        # plano, que se descarga aparte. Si solo falla esto último, el CLI sí
        # queda actualizado y el servidor se reintenta una vez.
        daemon_failed=0
        if (( rc != 0 )) && [[ $OUT == *"CLI update succeeded, but the background server update failed"* ]]; then
          daemon_failed=1
        fi
        if (( rc != 0 && ! daemon_failed )); then
          fail "$(T "no se pudo actualizar")"; show_tail
        else
          after=$(cli_version codex)
          if [[ -z $after || -z $before ]]; then
            cx_warns+=("$(T "versión sin confirmar")")
          elif [[ $before == $after ]]; then
            cli_part="$after · $(T "al día")"
          else
            cli_part="$(fmt_ver "$before" "$after")"
            UPDATED+=("codex  $before → $after"); RESTART+=("$(T "sesiones de %s" "codex")")
          fi
          if (( ! daemon_failed )) && [[ ! -x $CODEX_DAEMON_BIN ]]; then
            srv=""
          elif (( ! daemon_failed )); then
            [[ -n $after && $(codex_daemon_version) == $after ]] && srv="$(T "servidor al día")" \
              || cx_warns+=("$(T "versión del servidor sin confirmar tras actualizar")")
          else
            # Observado varias veces: la descarga falla dentro de
            # `codex update` y funciona con `codex app-server daemon update`.
            # Solo se muestra el resultado final; el fallo intermedio, solo si
            # ha tenido consecuencias. Todo queda en el log.
            cause=$(codex_error_cause)
            d_mid=$(codex_daemon_version)
            SPIN_MSG="$(T "reintentando el servidor en segundo plano")"
            if quiet retry_codex_daemon; then
              d_after=$(codex_daemon_version)
              if [[ -z $d_after ]]; then
                cx_warns+=("$(T "el reintento terminó bien, pero no se encuentra el servidor (%s)" "$CODEX_DAEMON_BIN")")
              elif [[ $d_after != $after ]]; then
                cx_warns+=("$(T "servidor %s distinto del CLI %s" "$d_after" "$after")")
              elif [[ $d_before == $d_after ]]; then
                srv="$(T "servidor al día")"
              elif [[ $d_mid != $d_after ]]; then
                srv="$(T "servidor") $(fmt_ver "${d_mid:-$(T "no instalado")}" "$d_after") $(T "(el primer intento falló: %s; actualizado en el reintento)" "${cause:-log}")"
                UPDATED+=("$(T "codex (servidor)")  ${d_mid:-$(T "no instalado")} → $d_after")
              else
                srv="$(T "servidor") $(fmt_ver "${d_before:-$(T "no instalado")}" "$d_after") $(T "(se actualizó en el primer intento pese al error)")"
                UPDATED+=("$(T "codex (servidor)")  ${d_before:-$(T "no instalado")} → $d_after")
              fi
            else
              cause=$(codex_error_cause)
              cx_warns+=("$(T "servidor sin actualizar (instalado: %s): %s; reinténtalo con: codex app-server daemon update" "$(codex_daemon_version || print –)" "${cause:-log}")")
            fi
          fi
        fi
      fi
      [[ -n $cli_part ]] && ok "$cli_part${srv:+ · $srv}"
      for w in $cx_warns; do warn "$w"; done
    fi
  fi
fi

# --- macOS (solo informa, no instala) -----------------------------------------
if want macos; then
  section macos "macOS"
  current=$(sw_vers -productVersion 2>/dev/null)
  if [[ -z $SU_PID ]]; then
    skipped "$(T "softwareupdate no disponible")"
  else
    spin_start "softwareupdate -l"
    wait $SU_PID 2>/dev/null; SU_PID=""
    spin_stop
    su_rc=$(<"$SU_TMP.rc" 2>/dev/null); su_out=$(<"$SU_TMP" 2>/dev/null)
    print -r -- "$(T "--- salida de: %s (código %s) ---" "softwareupdate -l" "${su_rc:-?}")"$'\n'"$su_out" >> "$LOG_FILE"
    if [[ $su_rc != 0 ]]; then
      warn "$(T "no se pudo consultar (softwareupdate, código %s)" "${su_rc:-?}")"
    elif [[ $su_out == *"No new software available"* ]]; then
      ok "${current:+$current · }$(T "al día")"
    else
      # Formato documentado: "Title: macOS …, Version: 27.3.1, Size: …"
      MACOS_AVAIL=$(sed -nE 's/^[[:space:]]*Title: ([^,]+), Version: ([^,]+),.*/\1 (\2)/p' <<< "$su_out" | paste -sd ';' - | sed 's/;/; /g')
      if [[ -n $MACOS_AVAIL ]]; then
        row "↑" "$C_BLUE" "$LABEL" "$(T "disponible: %s · no se instala (Ajustes → General → Actualización de software)" "$MACOS_AVAIL")" "$(elapsed)"
      else
        warn "$(T "respuesta no reconocida (ver log)")"
      fi
    fi
  fi
fi

# --- Verificación final -------------------------------------------------------
# Cada pendiente se apunta a su componente (brew o mas), que deja de limpiarse.
verify_pending() {
  local COMP=$1; shift
  local data rc
  spin_start "$*"
  data=$(bounded "$@" 2>>"$LOG_FILE"); rc=$?
  spin_stop
  if (( rc )) && ! [[ $1 == brew && $# -gt 4 && $rc == 1 && -n $data ]]; then
    fail "$(T "consulta final fallida: %s" "$*")"; return
  fi
  if [[ $1 == brew ]]; then data=$(pretty_brew <<< "$data" | drop_manual)
  else data=$(mas_filter <<< "$data" | pretty_mas); fi
  [[ -n $data ]] || return 0
  LEFT+="$data"$'\n'
  BLOCK[$COMP]=1
  LEFT_COMPS+=("$COMP")
}
if want brew || want mas; then
  section verify "$(T "Verificación")"
  LEFT="" LEFT_COMPS=() n_fail=${#FAILED}
  if want brew; then
    verify_pending brew brew outdated --verbose --formula
    verify_pending brew brew outdated --verbose --cask
    (( ${#GREEDY_INSTALLED} )) && verify_pending brew brew outdated --verbose --cask --greedy-auto-updates "${GREEDY_INSTALLED[@]}"
  fi
  want mas && verify_pending mas mas outdated
  if [[ -n $LEFT ]]; then
    COMP=${LEFT_COMPS[1]}
    warn "$(T "siguen pendientes:")"
    print -rn -- "$LEFT" | sort -u | while IFS= read -r l; do
      v=${l#*  }; sub "•" "$C_YELLOW" "${l%%  *}" "$(fmt_ver "${v% → *}" "${v##* → }")"
    done
  elif (( ${#FAILED} == n_fail )); then
    where=()
    want brew && where+=(Homebrew)
    want mas && where+=("App Store")
    ok "$(T "nada pendiente en %s" "${(j:, :)where}")"
  fi
fi

# --- Limpieza -----------------------------------------------------------------
# Cada limpieza se omite solo si su componente ha tenido una incidencia.
size_of() { du -sch "$@" 2>/dev/null | tail -n 1 | cut -f1 | tr -d ' '; }
omitted() { parts+=("${C_DIM}$1 ⏭ $(T "(incidencia en %s)" "$2")${C_RESET}"); }

clean_brew() {
  local COMP=brew removed=0
  SPIN_MSG="brew autoremove"
  if ! quiet brew autoremove; then
    fail "$(T "brew autoremove falló")"; show_tail; parts+=("Homebrew ✘"); return
  fi
  [[ $OUT =~ 'Autoremoving ([0-9]+)' ]] && removed=${match[1]}
  SPIN_MSG="brew cleanup --prune=all"
  if quiet brew cleanup --prune=all; then
    if [[ $OUT =~ 'freed approximately ([^ ]+) of disk' ]]; then
      FREED+=("Homebrew ≈${match[1]}"); parts+=("Homebrew ≈${match[1]}")
    else
      parts+=("Homebrew $(T "limpio")")
    fi
    (( removed )) && parts[-1]+=" + $(T "%s huérfanas" "$removed")"
  else
    fail "$(T "brew cleanup falló")"; show_tail; parts+=("Homebrew ✘")
  fi
}

# El instalador nativo de Claude Code guarda cada versión en VERSIONS y no
# borra las antiguas. Se conservan la activa (destino de ~/.local/bin/claude)
# y las que estén en ejecución (sesiones abiertas). Si no se puede saber cuál
# es la activa, no se borra nada.
clean_claude_versions() {
  local COMP=claude desc="$(T "versiones antiguas de Claude")"
  local link="$HOME/.local/bin/claude" dir="$HOME/.local/share/claude/versions"
  [[ -d $dir ]] || { parts+=("Claude $(T "limpio")"); return 0; }
  if [[ ! -L $link || ! -e $link ]]; then
    warn "$desc: $(T "no se encuentra la versión activa, no se borra nada")"; parts+=("Claude ⚠"); return
  fi
  dir=${dir:A}
  local active=${link:A} v
  [[ $active == "$dir/"* && -f $active ]] || { warn "$desc: $(T "destino inesperado")"; parts+=("Claude ⚠"); return; }
  # Solo se comprueban archivos abiertos si hay algo que se pueda borrar.
  local -a candidates=()
  for v in "$dir"/*(N.); do
    [[ ${v:t} == <->.<->.<-> ]] || continue
    [[ ${v:A} == $active ]] && continue
    candidates+=("$v")
  done
  if (( ! ${#candidates} )); then parts+=("Claude $(T "limpio")"); return; fi

  local opened
  # Una lista vacía con +D es ambigua. Se consulta lo abierto por el usuario
  # y se retienen únicamente rutas del directorio de versiones.
  spin_start "$(T "lsof (versiones de Claude en uso)")"
  opened=$(bounded lsof -nP -Fn -u "$UID" 2>>"$LOG_FILE" |
    awk -v prefix="n$dir/" '/^n/{seen=1} index($0,prefix)==1 {print substr($0,2)} END{exit !seen}')
  local lsof_rc=$?
  spin_stop
  (( lsof_rc )) && { warn "$desc: $(T "lsof no confirmó los archivos abiertos, se conserva todo")"; parts+=("Claude ⚠"); return; }
  local -a in_use=("${(@f)opened}") old=()
  local kept=0
  for v in "${candidates[@]}"; do
    (( ${in_use[(Ie)$v]} )) && { (( kept++ )); continue; }
    old+=("$v")
  done
  local in_use_txt=""
  (( kept )) && in_use_txt=" $(T "(%s en uso)" "$kept")"
  if (( ! ${#old} )); then parts+=("Claude $(T "limpio")$in_use_txt"); return; fi

  local size=$(size_of "${old[@]}")
  [[ ${link:A} == $active ]] || { warn "$desc: $(T "cambió la versión activa")"; parts+=("Claude ⚠"); return; }
  if quiet rm -f -- "${old[@]}"; then
    parts+=("Claude $(plural ${#old} "versión borrada" "versiones borradas") (≈$size)$in_use_txt")
    FREED+=("Claude ≈$size")
  else
    fail "$desc"; show_tail; parts+=("Claude ✘")
  fi
}

# Conserva las entradas válidas de npm.
clean_npm_cache() {
  local COMP=codex
  command -v npm >/dev/null || return 0
  SPIN_MSG="npm cache verify"
  if quiet npm cache verify; then
    parts+=("$(T "npm verificada")")
  else
    fail "$(T "npm cache verify falló")"; show_tail; parts+=("npm ✘")
  fi
}

# Podcasts guarda entero cada episodio que se reproduce (StreamedMedia), aunque
# las descargas estén desactivadas. Se borran esos episodios y los sueltos de su
# caché; nunca la biblioteca, los ajustes ni las carátulas. Con la app abierta no
# se toca nada. La segunda carpeta es la que usaban otras versiones de macOS.
clean_podcasts() {
  local COMP=podcasts d rc size
  local cache="$HOME/Library/Group Containers/243LU875E5.groups.com.apple.podcasts/Library/Cache"
  local old="$HOME/Library/Containers/com.apple.podcasts/Data/tmp"
  local -a files=()
  for d in "$cache" "$old" "$cache/Assets/StreamedMedia" "$old/StreamedMedia"; do
    [[ -e $d || -L $d ]] || continue
    if [[ ${d:A} != "${HOME:A}/${d#$HOME/}" ]]; then
      warn "Podcasts: $(T "la caché no está donde se esperaba, no se borra nada")"; parts+=("Podcasts ⚠"); return
    fi
    if ! ls -- "$d" >/dev/null 2>>"$LOG_FILE"; then
      warn "Podcasts: $(T "macOS no da permiso para ver su caché")"; parts+=("Podcasts ⚠"); return
    fi
    # Todo menos carpetas; ** no sigue enlaces
    [[ $d == */StreamedMedia ]] && files+=("$d"/**/*(ND^/))
  done
  files+=("$cache"/*.(mp3|m4a|aac|wav|mp4|m4v|mov)(N.))
  if (( ! ${#files} )); then parts+=("Podcasts $(T "limpio")"); return; fi
  pgrep -f -- '/Podcasts\.app/Contents/MacOS/Podcasts( |$)' >/dev/null 2>>"$LOG_FILE"; rc=$?
  if (( rc == 0 )); then parts+=("${C_DIM}Podcasts ⏭ $(T "(está abierta)")${C_RESET}"); return; fi
  if (( rc != 1 )); then
    warn "Podcasts: $(T "no se pudo saber si está abierta, no se borra nada")"; parts+=("Podcasts ⚠"); return
  fi
  size=$(size_of "${files[@]}")
  SPIN_MSG="$(T "episodios de Podcasts")"
  if quiet rm -f -- "${files[@]}"; then
    parts+=("Podcasts ≈$size"); FREED+=("Podcasts ≈$size")
  else
    fail "Podcasts: $(T "no se pudieron borrar todos los episodios")"; show_tail; parts+=("Podcasts ✘")
  fi
}

# Cachés que se vuelven a crear solas: compilaciones de Go, instaladores y restos
# de extensiones de VS Code, y análisis de Mole. De VS Code solo se toca lo que
# tiene más de una hora: lo reciente puede ser de una instalación en marcha.
clean_dev() {
  local COMP=dev d f kb left total=0 failed=0
  local go="$HOME/Library/Caches/go-build" mole="$HOME/.cache/mole/analyzer"
  local vsix="$HOME/Library/Application Support/Code/CachedExtensionVSIXs" exts="$HOME/.vscode/extensions"
  local -a names=() vs=()
  for d in "$go" "$vsix" "$exts" "$mole"; do
    [[ -e $d || -L $d ]] || continue
    if [[ ${d:A} != "${HOME:A}/${d#$HOME/}" ]]; then
      warn "$(T "Desarrollo"): $(T "una caché no está donde se esperaba, no se borra nada")"; parts+=("$(T "Desarrollo") ⚠"); return
    fi
  done
  spin_start "$(T "midiendo cachés de desarrollo")"
  # Con menos de 1 MB no merece la pena (Go deja siempre unos KB)
  local -A size_kb=()
  [[ -d $go ]] && command -v go >/dev/null && [[ $(bounded go env GOCACHE 2>>"$LOG_FILE") == "$go" ]] && size_kb[Go]=$(kb_of "$go")
  vs=("$vsix"/*(ND.mh+0))
  # Restos de instalaciones a medias: nombre temporal y fuera de la lista de instaladas
  if [[ -r $exts/extensions.json ]]; then
    for f in "$exts"/.*(N/mh+0); do
      [[ ${f:t} =~ '^\.[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$' ]] || continue
      grep -qF -- "${f:t}" "$exts/extensions.json" || vs+=("$f")
    done
  fi
  (( ${#vs} )) && size_kb[VSCode]=$(kb_of "${vs[@]}")
  [[ -d $mole ]] && size_kb[Mole]=$(kb_of "$mole")
  spin_stop
  for d in Go "VS Code" Mole; do
    kb=${size_kb[${d/ /}]:-0}
    (( kb >= 1024 )) || continue
    SPIN_MSG="$(T "caché de %s" "$d")"
    case $d in
      Go) quiet go clean -cache && left=$(kb_of "$go") ;;
      "VS Code") quiet find "${vs[@]}" -delete && left=0 ;;
      Mole) quiet find "$mole" -mindepth 1 -delete && left=$(kb_of "$mole") ;;
    esac || { fail "$(T "caché de %s: no se pudo borrar toda" "$d")"; show_tail; failed=1; continue; }
    names+=("$d"); (( total += kb > left ? kb - left : 0 ))
  done
  if (( ${#names} )); then
    d=$(human_bytes $(( total * 1024 )))
    parts+=("${(j:, :)names} ≈$d"); FREED+=("${(j:, :)names} ≈$d")
  elif (( ! failed )); then
    parts+=("$(T "Desarrollo") $(T "limpio")")
  fi
  (( failed )) && parts+=("$(T "Desarrollo") ✘")
  return 0
}
# Espacio real en KB
kb_of() { local kb; kb=$(du -sck -- "$@" 2>/dev/null | tail -n 1 | cut -f1); print -r -- "${kb:-0}"; }

TM_DATE_RE='^[0-9]{4}-[0-9]{2}-[0-9]{2}-[0-9]{6}$'
tm_snapshot_dates() {
  local data line
  data=$(bounded tmutil listlocalsnapshotdates / 2>>"$LOG_FILE") || return 1
  [[ -n $data ]] || return 1
  for line in "${(@f)data}"; do
    [[ $line == 'Snapshot dates for disk /:' || -z $line ]] && continue
    [[ $line =~ $TM_DATE_RE ]] || return 1
    print -r -- "$line"
  done
  return 0
}

# Time Machine copia a un disco dedicado: sus snapshots locales en el disco
# principal sobran. Si hay una copia en curso, el snapshot está en uso y se omite.
# Solo se tocan los de Time Machine del disco principal: ni los del sistema
# (com.apple.os.update-…) ni las copias del disco externo (….backup).
clean_tm_snapshots() {
  local state data
  spin_start "tmutil status"
  state=$(bounded tmutil status 2>>"$LOG_FILE") || state=""
  spin_stop
  if [[ $state == *'Running = 1;'* ]]; then
    skipped "$(T "copia en curso, se omite para no interrumpirla")"; return
  fi
  [[ $state == *'Running = 0;'* ]] || { warn "$(T "estado de Time Machine desconocido")"; return; }
  data=$(tm_snapshot_dates) || { fail "$(T "no se pudieron consultar los snapshots")"; return; }
  local -a dates=("${(@f)data}")
  [[ -n $data ]] || dates=()
  if (( ! ${#dates} )); then ok "$(T "ningún snapshot local")"; return; fi
  # Siempre con el punto de montaje (/), nunca con la fecha: `deletelocalsnapshots
  # <fecha>` actúa "on all mounted disks", y las copias del disco externo usan el
  # mismo formato de fecha (…<fecha>.backup). Con "/" solo se toca el disco principal.
  local free_before free_after freed n=${#dates} what
  free_before=$(apfs_free_bytes)
  check_ticket || return
  SPIN_MSG="tmutil deletelocalsnapshots / ($n)"
  quiet sudo -n tmutil deletelocalsnapshots / || { fail "$(T "fallo al borrar")"; show_tail; return; }
  data=$(tm_snapshot_dates) || { fail "$(T "borrado sin verificar")"; return; }
  local -a left=("${(@f)data}")
  [[ -n $data ]] || left=()
  if (( ${#left} )); then
    fail "$(T "no se pudieron borrar %s (%s)" "${#left}" "${(j:, :)left}")"; show_tail; return
  fi
  what=$(plural $n eliminado eliminados)
  spin_start "$(T "midiendo el espacio liberado")"
  free_after=$(apfs_free_settled)
  spin_stop
  if [[ $free_before == <-> && $free_after == <-> ]] && (( free_after > free_before )); then
    freed=$(human_bytes $(( free_after - free_before )))
    ok "$what (${(j:, :)dates}) · $(T "%s liberados" "$freed")"
    FREED+=("Time Machine $freed")
  else
    # Otro proceso escribió a la vez, o no se pudo leer el espacio libre
    ok "$what (${(j:, :)dates}) · $(T "espacio liberado no medible")"
  fi
}

CLEAN_FREED=0
if (( CLEAN )); then
  FREE_BEFORE_CLEAN=$(apfs_free_bytes)
  if want brew || want claude || want codex || want podcasts || want dev; then
    section clean "$(T "Limpieza")"
    parts=() n_issues=$(( ${#FAILED} + ${#WARNINGS} ))
    if want brew;   then blocked brew   && omitted Homebrew Homebrew || clean_brew; fi
    if want claude; then blocked claude && omitted Claude claude     || clean_claude_versions; fi
    if want codex;  then blocked codex  && omitted npm codex         || clean_npm_cache; fi
    if want podcasts; then clean_podcasts; fi
    if want dev;    then clean_dev; fi
    summary=${(j: · :)parts}
    n_skip=${#${(M)parts:#*⏭*}}
    if (( ${#FAILED} + ${#WARNINGS} > n_issues )); then
      row "⚠" "$C_YELLOW" "$LABEL" "$summary" "$(elapsed)"
    elif (( ${#parts} && n_skip == ${#parts} )); then
      row "⏭" "$C_DIM" "$LABEL" "$summary"
    else
      ok "$summary"
    fi
  fi
  if want tm; then
    section tm "Time Machine"
    if blocked global; then skipped "$(T "omitido: se perdió la autorización de administrador")"
    else clean_tm_snapshots; fi
  fi
  FREE_AFTER_CLEAN=$(apfs_free_bytes)
  if [[ $FREE_BEFORE_CLEAN == <-> && $FREE_AFTER_CLEAN == <-> ]] && (( FREE_AFTER_CLEAN > FREE_BEFORE_CLEAN )); then
    CLEAN_FREED=$(( FREE_AFTER_CLEAN - FREE_BEFORE_CLEAN ))
  fi
fi
timing

# Rotación de logs: solo la bloquea un error (para conservar los anteriores).
# El log actual nunca se borra.
OLD_LOGS=()
if (( CLEAN && ! ${#FAILED} )); then
  OLD_LOGS=("$LOG_DIR"/macupdate-<->-<->.log(N.On))
  OLD_LOGS=("${(@)OLD_LOGS[LOG_KEEP+1,-1]}")
  if (( ${#OLD_LOGS} )); then
    rm -f -- "${OLD_LOGS[@]}" || { COMP=logs LABEL=Logs; warn "$(T "rotación de logs incompleta")"; OLD_LOGS=(); }
  fi
fi

# --- Resumen ------------------------------------------------------------------
echo
if (( DRY )); then
  set_title "$(T "macupdate · simulación")"
  row "○" "$C_DIM" "$(T "Simulación")" "$(T "finalizada: no se ha instalado ni borrado nada")"
  (( ${#FAILED} == 0 )); exit $?
fi

if (( ${#FAILED} )); then STATUS=errores; elif (( ${#WARNINGS} )); then STATUS=avisos; else STATUS=ok; fi
FREE_END=$(apfs_free_bytes)
print -r -- "$(T "Espacio libre APFS al terminar: %s bytes" "${FREE_END:-?}")" >> "$LOG_FILE"

# Historial: una línea por ejecución (fecha, versión, segundos, actualizados,
# bytes liberados medidos en la limpieza, resultado)
MONTH_STATS=""
HIST_ROW=("$(date '+%Y-%m-%dT%H:%M:%S')" "$VERSION" "$SECONDS" "${#UPDATED}" "$CLEAN_FREED" "$STATUS")
if print -r -- "${(pj:\t:)${(@)HIST_ROW}}" >> "$HISTORY_FILE" 2>/dev/null; then
  MONTH_STATS=$(awk -F'\t' -v m="$(date +%Y-%m)" 'index($1, m) == 1 { n++; u += $4; f += $5 } END { print n + 0, u + 0, f + 0 }' "$HISTORY_FILE")
fi

# Recuadro con el resumen
box() {
  local title=$1; shift
  local -a lines=("$@")
  local w=40 l v max=$(( COLS - 4 ))
  for l in $lines; do v=$(vis "$l"); (( ${#v} > w )) && w=${#v}; done
  (( w > max )) && w=$max
  print -r -- "${C_DIM}╭─${C_RESET} ${C_BOLD}$title${C_RESET} ${C_DIM}$(repchar ─ $(( w - ${#title} - 1 )))╮${C_RESET}"
  for l in $lines; do
    v=$(vis "$l")
    if (( ${#v} > w )); then l="${v[1,w-1]}…"; v=$l; fi
    print -r -- "${C_DIM}│${C_RESET} $l$(spaces $(( w - ${#v} )))${C_DIM} │${C_RESET}"
  done
  print -r -- "${C_DIM}╰$(repchar ─ $(( w + 2 )))╯${C_RESET}"
}
K=12
lines=()
if (( ${#UPDATED} )); then
  lines+=("${C_BOLD}$(T "Actualizado ahora (%s)" "${#UPDATED}")${C_RESET}")
  for u in $UPDATED; do lines+=("  • $(fmt_item "$u")"); done
elif (( ${#FAILED} || ${#WARNINGS} )); then
  lines+=("$(T "Sin actualizaciones confirmadas")")
else
  lines+=("$(T "Nada que actualizar: todo estaba actualizado")")
fi
[[ -n $MACOS_AVAIL ]] && lines+=("${(r:K:)${:-macOS}} ${C_BLUE}$(T "%s disponible" "$MACOS_AVAIL")${C_RESET}")
(( ${#RESTART} )) && lines+=("${(r:K:)${:-$(T "Reinicia")}} ${C_YELLOW}${(j:, :)${(u)RESTART}}${C_RESET}")
(( ${#FREED} )) && lines+=("${(r:K:)${:-$(T "Liberado")}} ${(j: · :)FREED}")
if [[ $FREE_START == <-> && $FREE_END == <-> ]]; then
  free_delta=$(( FREE_END - FREE_START ))
  if (( free_delta < 0 )); then
    free_diff="−$(human_bytes $(( -free_delta )))"
    # Si no se ha instalado nada, la bajada viene de otros procesos del sistema
    (( ${#UPDATED} )) || free_diff+=", $(T "otros procesos")"
  else
    free_diff="+$(human_bytes $free_delta)"
  fi
  lines+=("${(r:K:)${:-$(T "Disco libre")}} $(human_bytes_1d $FREE_START) → $(human_bytes_1d $FREE_END) ${C_DIM}($free_diff)${C_RESET}")
fi
(( ${#OLD_LOGS} )) && lines+=("${(r:K:)${:-Logs}} $(plural ${#OLD_LOGS} "antiguo eliminado" "antiguos eliminados") $(T "(se conservan %s)" "$LOG_KEEP")")
if [[ -n $MONTH_STATS ]]; then
  ms=(${=MONTH_STATS})
  lines+=("${(r:K:)${:-$(T "Este mes")}} $(plural ${ms[1]} ejecución ejecuciones) · $(plural ${ms[2]} actualización actualizaciones) · $(T "%s liberados" "$(human_bytes ${ms[3]})")")
fi
lines+=("${(r:K:)${:-$(T "Duración")}} $(( SECONDS / 60 ))m $(( SECONDS % 60 ))s")
box "$(T "Resumen")" "${lines[@]}"

# Enlace clicable al log (OSC 8; Kitty lo admite). El texto es la propia ruta.
log_link() {
  if (( HAS_TTY )); then printf '\e]8;;file://%s\e\\%s\e]8;;\e\\' "$LOG_FILE" "$LOG_FILE"
  else print -rn -- "$LOG_FILE"; fi
}
# Notificación de macOS con el resultado
notify() {
  command -v osascript >/dev/null || return 0
  /usr/bin/timeout 10 osascript -e 'on run argv' -e 'display notification (item 2 of argv) with title (item 1 of argv)' -e 'end run' \
    "macupdate" "$1" >/dev/null 2>&1
  return 0
}

if (( ${#UPDATED} )); then NOTE="$(plural ${#UPDATED} actualizado actualizados)"; else NOTE="$(T "nada que actualizar")"; fi
if (( ${#FAILED} )); then
  print -r -- "${C_RED}${C_BOLD}✘ $(T "Terminado con errores"):${C_RESET}"
  for f in $FAILED; do print -r -- "   • $f"; done
  print -r -- "Log: $(log_link)"
  set_title "macupdate ✘"
  notify "✘ $(T "Terminado con errores") · $NOTE"
  exit 1
fi
if (( ${#WARNINGS} )); then
  print -r -- "${C_YELLOW}${C_BOLD}⚠ $(T "Terminado con avisos")${C_RESET} $(T "(revisa arriba)")"
  set_title "macupdate ⚠"
  notify "⚠ $(T "Terminado con avisos") · $NOTE"
elif (( ! CLEAN )); then
  print -r -- "${C_GREEN}✔${C_RESET} $(T "Actualizaciones comprobadas sin limpieza")"
  set_title "macupdate ✔"
  notify "✔ $(T "Sin limpieza") · $NOTE"
else
  print -r -- "${C_GREEN}${C_BOLD}✔ $(T "Todo actualizado y limpio")${C_RESET}"
  set_title "macupdate ✔"
  notify "✔ $(T "Todo actualizado y limpio") · $NOTE"
fi
print -r -- "Log: $(log_link)"
