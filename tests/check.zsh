#!/bin/zsh -f
set -eu
# TEST_LANG=en repite las mismas comprobaciones con la interfaz en inglés
export MACUPDATE_LANG=${TEST_LANG:-es}
unset MACUPDATE_CONFIG
typeset -A EN=(
  '1 pendiente' '1 pending'
  'Actualizado ahora' 'Updated now'
  'Actualizado ahora (1)' 'Updated now (1)'
  'Actualizado ahora (2)' 'Updated now (2)'
  'Limpieza.*VS Code, Mole ≈' 'Cleanup.*VS Code, Mole ≈'
  'My App.*sin confirmar' 'My App.*not confirmed'
  'Podcasts limpio' 'Podcasts clean'
  'Podcasts ⏭ (está abierta)' 'Podcasts ⏭ (it is open)'
  'Tiempo máximo' 'Time limit'
  'VS Code, Mole ≈8.0M · Desarrollo ✘' 'VS Code, Mole ≈8.0M · Developer ✘'
  'barra de menús' 'menu bar'
  'bloqueo' 'its lock'
  'consulta' 'query'
  'código' 'code'
  'eliminado (' '✔ Time Machine  1 deleted ('
  'guarda tus datos' 'save your work'
  'instálala a mano' 'install it yourself'
  'la abrió el instalador' 'the installer had opened it'
  'no da permiso' 'does not allow'
  'no está donde se esperaba' 'not where it should be'
  'no se ha cerrado' 'did not close'
  'no se pudo saber si está abierta' 'could not tell whether it is open'
  'omitida' 'skipped'
  'omitida: Foo está abierta' 'skipped: Foo is open'
  'reabierta' 'reopened'
  'siguen pendientes' 'still pending'
  'sin confirmar' 'not confirmed'
)
tt() { [[ $MACUPDATE_LANG == en ]] && print -r -- "${EN[$1]}" || print -r -- "$1"; }
script=${0:A:h:h}/macupdate.sh
root=$(mktemp -d)
root=${root:A}
trap 'pkill -f -- "$root/" 2>/dev/null; rm -rf -- "$root"' EXIT
mkdir "$root/bin"
cat > "$root/bin/mock" <<'MOCK'
#!/bin/zsh -f
name=${0:t}
echo "$name $*" >> "$HOME/calls"
case "$name $*" in
  'sudo -n true') [[ $CASE != ticket ]] || exit 1 ;;
  'sudo -n tmutil '*) [[ $CASE != delete ]] || exit 1; touch "$HOME/deleted" ;;
  'sudo -n mas upgrade'*) touch "$HOME/apps"
    [[ $CASE != mas(index|stale) ]] || echo "Update progress cannot be displayed==> Updated My App (2.0) in $HOME/Apps/My App.app" ;;
  'softwareupdate -l') echo 'No new software available.' ;;
  'brew update') if [[ $CASE == timeout ]]; then sleep 4; fi; if [[ $CASE == retry && ! -f $HOME/once ]]; then touch "$HOME/once"; echo 'Connection reset' >&2; exit 1; fi ;;
  'brew outdated --verbose --formula')
    if [[ $CASE == query && -f $HOME/seen ]]; then exit 2; fi
    touch "$HOME/seen"
    if [[ $CASE == versions && ! -f $HOME/pkg ]]; then echo 'foo (1.0) < 2.0'; fi ;;
  'brew upgrade --formula foo') touch "$HOME/pkg" ;;
  'brew list --cask -1') [[ $CASE != dup ]] || echo antigravity-cli ;;
  'brew outdated --verbose --cask --greedy-auto-updates antigravity-cli')
    # Como el brew real: código 1 si un cask nombrado está pendiente
    [[ -f $HOME/caskdone ]] || { echo 'antigravity-cli (1.0) != 2.0'; exit 1; } ;;
  'brew upgrade --cask '*antigravity-cli) touch "$HOME/caskdone" ;;
  'brew list --cask --versions antigravity-cli') echo 'antigravity-cli 2.0' ;;
  'brew outdated --verbose --cask')
    [[ $CASE != dup || -f $HOME/caskdone ]] || echo 'antigravity-cli (1.0) != 2.0'
    [[ $CASE != manual ]] || echo 'handmade (1.9.2) != 1.9.3'
    [[ $CASE != app* || -f $HOME/caskdone ]] || echo 'foo (1.0) != 2.0' ;;
  'brew info --cask --json=v2 foo') print -r -- "{\"casks\":[{\"artifacts\":[{\"app\":[\"Foo.app\"],\"target\":\"$HOME/Apps/Foo.app\"}]}]}" ;;
  'brew upgrade --cask foo') touch "$HOME/caskdone"
    if [[ $CASE == appinstaller ]]; then nohup "$HOME/Apps/Foo.app/Contents/MacOS/foo" >/dev/null 2>&1 &!; sleep 0.5; fi ;;
  'brew list --cask --versions foo') echo 'foo 2.0' ;;
  'lsappinfo find '*) echo 'ASN:0x0-0x1:' ;;
  'lsappinfo info '*) echo " !cgsConnection type=\"$KIND\" flavor=[ NULL ]" ;;
  'osascript -e quit app '*) [[ $CASE == appstuck ]] || pkill -f -- "$HOME/Apps/Foo.app/Contents/MacOS/" ;;
  'osascript '*) : ;;
  'go env GOCACHE') [[ $CASE == devgootra ]] && echo /otra || echo "$HOME/Library/Caches/go-build" ;;
  'go clean -cache') [[ $CASE != devgofail ]] || exit 1; mv "$HOME/Library/Caches/go-build/00" "$HOME/go-vaciada" ;;
  'open -g '*) nohup "$2/Contents/MacOS/foo" >/dev/null 2>&1 &! ;;
  'brew list --formula --versions foo') echo 'foo 2.0' ;;
  'mas outdated')
    if [[ $CASE == masfail && -f $HOME/store ]]; then exit 1; fi
    touch "$HOME/store"
    if [[ $CASE == (versions|masindex|masstale) && ! -f $HOME/apps ]]; then echo '123 My App (1.0 -> 2.0)'; fi ;;
  'mas list') [[ $CASE == mas(index|stale) ]] || echo '123 My App (2.0)' ;;
  *' --version'|'npm view '*) echo 1.2.3 ;;
  'lsof '*) [[ $CASE != lsof ]] || exit 1; echo "n$HOME/.local/share/claude/versions/1.1.1" ;;
  'tmutil status') if [[ $CASE == busy ]]; then echo "Running = 1;"; exit 0; fi; [[ $CASE != unknown ]] || exit 1; echo 'Running = 0;' ;;
  'tmutil listlocalsnapshotdates /')
    if [[ -f $HOME/deleted && $CASE == post ]]; then exit 1; fi
    echo 'Snapshot dates for disk /:'
    [[ -f $HOME/deleted ]] || echo 2026-12-19-160815 ;;
  'diskutil '*) echo 100 ;;
  'plutil -extract CFBundleShortVersionString '*) [[ $CASE == masstale ]] && echo 1.0 || echo 2.0 ;;
  'plutil -extract LSUIElement '*) [[ $CASE != appplist ]] || echo true ;;
  'plutil -extract '*) : ;;
  'plutil '*) cat ;;
esac
exit 0
MOCK
chmod +x "$root/bin/mock"
for cmd in sudo brew mas claude codex npm lsof tmutil diskutil plutil launchctl open osascript softwareupdate lsappinfo go; do
  ln -s mock "$root/bin/$cmd"
done
# Lo mismo, pero sin mas instalado
mkdir "$root/nomas"; cp -R "$root/bin/" "$root/nomas/"; rm "$root/nomas/mas"
# Podcasts se simula: no depende de que la tengas abierta. Lo demás usa el pgrep real
cat > "$root/bin/pgrep" <<'MOCK'
#!/bin/zsh -f
[[ "$*" == *Podcasts* ]] || exec /usr/bin/pgrep "$@"
echo "pgrep $*" >> "$HOME/calls"
case $CASE in podopen) echo 123 ;; podpgrep) exit 3 ;; *) exit 1 ;; esac
MOCK
chmod +x "$root/bin/pgrep"
# SCENARIOS="a b" limita la ejecución a esos escenarios
for scenario in ${=SCENARIOS:-dry skip query masfail ticket lsof unknown post delete versions retry busy timeout lock active manual appbar appfgno appfgyes appfgsay_no appstuck appclosed appplist appinstaller dup masindex masstale podclean podopen podpgrep podlink podperm podnone poddry podskip devclean devgofail devgootra devlink devdry nomas nodaemon}; do
  export CASE=$scenario HOME="$root/$scenario"
  dir="$HOME/.local/share/claude/versions"
  daemon="$HOME/.codex/packages/app-server-daemon/current/bin"
  mkdir -p "$dir" "$HOME/.local/bin" "$daemon"
  touch "$dir/1.2.3"
  if [[ $scenario != active ]]; then touch "$dir"/{1.1.1,1.0.0}; fi
  ln -s "$dir/1.2.3" "$HOME/.local/bin/claude"
  [[ $scenario == nodaemon ]] || ln -s "$root/bin/mock" "$daemon/codex"
  if [[ $scenario == (dup|manual) ]]; then
    mkdir -p "$HOME/.config/macupdate"
    print -r -- $'GREEDY_CASKS=(antigravity-cli  # uno\n  otro)\nMANUAL_CASKS=(handmade)' > "$HOME/.config/macupdate/config.zsh"
  fi
  bin="$root/bin"; [[ $scenario != nomas ]] || bin="$root/nomas"
  args=()
  case $scenario in dry) args=(--dry-run);; skip) args=(--no-cleanup);; esac
  if [[ $scenario == pod* ]]; then
    args=(--only podcasts)
    [[ $scenario != poddry ]] || args+=(--dry-run)
    [[ $scenario != podskip ]] || args+=(--no-cleanup)
    podg="$HOME/Library/Group Containers/243LU875E5.groups.com.apple.podcasts"
    podd="$HOME/Library/Containers/com.apple.podcasts/Data"
    podcache=("$podg/Library/Cache/Assets/StreamedMedia/a b.mp3" "$podg/Library/Cache/Assets/StreamedMedia/sub/.c.mp3" "$podd/tmp/StreamedMedia/d.mp3" "$podg/Library/Cache/E.m4a")
    podkeep=("$podg/Documents/MTLibrary.sqlite" "$podg/Library/Cache/Assets/Artwork/f.heic" "$podg/Library/Cache/otro.json" "$podd/Documents/PodcastsDB.plist" "$podd/tmp/x.heic" "$HOME/fuera/g.mp3")
    for f in $podkeep; do mkdir -p "${f:h}"; echo x > "$f"; done
    [[ $scenario == podnone ]] || for f in $podcache; do mkdir -p "${f:h}"; echo x > "$f"; done
    [[ $scenario != podclean ]] || ln -s "$HOME/fuera" "$podg/Library/Cache/Assets/StreamedMedia/enlace"
    if [[ $scenario == podlink ]]; then
      mv "$podg/Library/Cache/Assets/StreamedMedia" "$HOME/otra"
      ln -s "$HOME/otra" "$podg/Library/Cache/Assets/StreamedMedia"
    fi
    [[ $scenario != podperm ]] || chmod 000 "$podd/tmp"
  fi
  if [[ $scenario == dev* ]]; then
    args=(--only dev)
    [[ $scenario != devdry ]] || args+=(--dry-run)
    ex="$HOME/.vscode/extensions"
    vsix="$HOME/Library/Application Support/Code/CachedExtensionVSIXs"
    left1="$ex/.2e64b895-023a-4c9c-b4b6-723d24198b18" used1="$ex/.3e64b895-023a-4c9c-b4b6-723d24198b18" new1="$ex/.4e64b895-023a-4c9c-b4b6-723d24198b18"
    devgone=("$HOME/Library/Caches/go-build/00/a" "$vsix/pub.ext-1.0" "$left1/bin/x" "$HOME/.cache/mole/analyzer/a.cache" "$HOME/.cache/mole/analyzer/sub/b.cache")
    devkeep=("$used1/bin/x" "$new1/bin/x" "$vsix/pub.nueva-2.0" "$ex/pub.ext-1.0/package.json" "$HOME/.cache/mole/installed_apps_cache" "$HOME/go/pkg/mod/m" "$HOME/fuera/g")
    for f in $devgone $devkeep; do mkdir -p "${f:h}"; dd if=/dev/zero of="$f" bs=1m count=2 2>/dev/null; done
    echo "[{\"relativeLocation\":\"${used1:t}\"}]" > "$ex/extensions.json"
    touch -t 202601010000 "$vsix/pub.ext-1.0" "$left1" "$used1"
    ln -s "$HOME/fuera" "$HOME/.cache/mole/analyzer/enlace"
    if [[ $scenario == devlink ]]; then
      mv "$HOME/.cache/mole/analyzer" "$HOME/otra"; ln -s "$HOME/otra" "$HOME/.cache/mole/analyzer"
    fi
  fi
  export KIND=Foreground
  [[ $scenario == appbar || $scenario == appstuck ]] && KIND=UIElement
  if [[ $scenario == app* ]]; then
    args=(--only brew)
    mkdir -p "$HOME/Apps/Foo.app/Contents/MacOS"
    print -r -- $'#!/bin/zsh -f\nwhile :; do sleep 1; done' > "$HOME/Apps/Foo.app/Contents/MacOS/foo"
    chmod +x "$HOME/Apps/Foo.app/Contents/MacOS/foo"
    [[ $scenario == appclosed || $scenario == appinstaller ]] || { nohup "$HOME/Apps/Foo.app/Contents/MacOS/foo" >/dev/null 2>&1 &! }
  fi
  foo_running() { pgrep -qf -- "$HOME/Apps/Foo.app/Contents/MacOS/"; }
  runner=$script
  if [[ $CASE == timeout ]]; then
    runner="$HOME/short.zsh"
    sed 's/^UPDATE_LIMIT=.*/UPDATE_LIMIT=1/' "$script" > "$runner"
  elif [[ $CASE == appstuck ]]; then
    runner="$HOME/short.zsh"
    sed 's/^QUIT_WAIT=.*/QUIT_WAIT=1/' "$script" > "$runner"
  elif [[ $CASE == lock ]]; then
    zmodload zsh/system
    mkdir -p "$HOME/Library/Logs/macupdate"
    lock="$HOME/Library/Logs/macupdate/.lock"
    : > "$lock"
    zsystem flock -f fd "$lock"
  fi
  rc=0
  if [[ $scenario == appfgyes || $scenario == appfgsay_no ]]; then
    answer=s; [[ $scenario == appfgyes ]] || answer=n
    { for i in {1..40}; do sleep 0.5; print -r -- $answer; done } 2>/dev/null |
      PATH="$bin:/usr/bin:/bin" script -q /dev/null /bin/zsh -f "$runner" "${args[@]}" > "$HOME/out" 2>&1 || rc=$?
  else
    PATH="$bin:/usr/bin:/bin" /bin/zsh -f "$runner" "${args[@]}" > "$HOME/out" 2>&1 || rc=$?
  fi
  [[ $scenario != podperm ]] || chmod 755 "$podd/tmp"
  reject() { cat "$HOME/out" "$HOME/calls"; echo "Fallo $scenario ($rc)"; exit 1; }
  case $scenario in lock|timeout|query|masfail|ticket|post|delete|devgofail) [[ $rc == 1 ]] || reject ;; *) [[ $rc == 0 ]] || reject ;; esac
  [[ -f $HOME/calls ]] && grep -q '^codex update' "$HOME/calls" && reject
  [[ -f $dir/1.2.3 ]] || reject
  if [[ $scenario == dev* ]]; then
    for f in $devkeep; do [[ -f $f ]] || reject; done
    n=0; for f in $devgone; do [[ ! -e $f ]] || (( ++n )); done
    case $scenario in
      devclean) (( n == 0 )) && [[ -d $HOME/.cache/mole/analyzer ]] && grep -q 'Go, VS Code, Mole ≈10M' "$HOME/out" || reject ;;
      devgofail) (( n == 1 )) && grep -q "$(tt 'VS Code, Mole ≈8.0M · Desarrollo ✘')" "$HOME/out" || reject ;;
      devgootra) (( n == 1 )) && grep -q "$(tt 'Limpieza.*VS Code, Mole ≈')" "$HOME/out" || reject; grep -q '^go clean' "$HOME/calls" && reject ;;
      devlink) (( n == 5 )) && grep -q "$(tt 'no está donde se esperaba')" "$HOME/out" || reject ;;
      devdry) (( n == 5 )) || reject; [[ -f $HOME/calls ]] && grep -q '^go' "$HOME/calls" && reject ;;
    esac
    echo "OK $scenario"; continue
  fi
  if [[ $scenario == pod* ]]; then
    for f in $podkeep; do [[ -f $f ]] || reject; done
    n=0; for f in $podcache; do [[ ! -e $f ]] || (( ++n )); done
    [[ -f $HOME/calls ]] && grep -Eq '^sudo|^brew|^npm' "$HOME/calls" && reject
    case $scenario in podclean|podnone) (( n == 0 )) || reject ;; *) (( n == 4 )) || reject ;; esac
    case $scenario in
      podclean) grep -q 'Podcasts ≈' "$HOME/out" || reject ;;
      podnone) grep -q "$(tt 'Podcasts limpio')" "$HOME/out" || reject ;;
      podopen) grep -q "$(tt 'Podcasts ⏭ (está abierta)')" "$HOME/out" || reject ;;
      podpgrep) grep -q "$(tt 'no se pudo saber si está abierta')" "$HOME/out" || reject ;;
      podlink) grep -q "$(tt 'no está donde se esperaba')" "$HOME/out" || reject ;;
      podperm) grep -q "$(tt 'no da permiso')" "$HOME/out" || reject ;;
      poddry|podskip) grep -q 'Podcasts' "$HOME/out" && reject ;;
    esac
    echo "OK $scenario"; continue
  fi
  if [[ $scenario == active ]]; then
    grep -q '^lsof ' "$HOME/calls" && reject
    grep -q '^npm cache verify' "$HOME/calls" || reject
  else
    [[ -f $dir/1.1.1 ]] || reject
  fi
  case $scenario in
    dry) grep -Eq '^sudo|^osascript|upgrade|[[:space:]]update|cleanup' "$HOME/calls" && reject ;;
    skip) grep -v '^osascript' "$HOME/calls" | grep -Eq 'autoremove|cleanup|tmutil|npm cache' && reject ;;
    # Cada incidencia bloquea solo la limpieza de su componente
    query) grep -Eq 'autoremove|brew cleanup' "$HOME/calls" && reject; grep -q '^npm cache verify' "$HOME/calls" && [[ -f $HOME/deleted ]] || reject ;;
    masfail) grep -q '^brew autoremove' "$HOME/calls" && [[ -f $HOME/deleted ]] || reject ;;
    ticket) grep -q '^brew autoremove' "$HOME/calls" || reject; grep -q '^sudo -n tmutil' "$HOME/calls" && reject ;;
    lsof) [[ -f $dir/1.0.0 && -f $HOME/deleted ]] || reject ;;
    lock) [[ ! -e $HOME/calls ]] && grep -q "$(tt bloqueo)" "$HOME/out" || reject ;;
    timeout) grep -q "$(tt 'Tiempo máximo')" "$HOME/out" || reject ;;
    busy|unknown) [[ ! -f $HOME/deleted ]] || reject ;;
    # Instalador manual: se avisa, no se actualiza ni queda como pendiente
    # Barra de menús: se cierra sin preguntar, se actualiza y se vuelve a cargar
    # Declara LSUIElement aunque en ejecución sea Foreground (ventana abierta):
    # cuenta como barra de menús, así que se cierra sin preguntar
    appplist) grep -q '^osascript -e quit app' "$HOME/calls" && [[ -f $HOME/caskdone ]] && foo_running || reject
            grep -q "$(tt 'barra de menús')" "$HOME/out" && ! grep -q "$(tt 'omitida')" "$HOME/out" || reject ;;
    # Cerrada antes y abierta por el instalador: se vuelve a cerrar
    appinstaller) [[ -f $HOME/caskdone ]] && ! foo_running && grep -q "$(tt 'la abrió el instalador')" "$HOME/out" || reject
            grep -q "$(tt 'guarda tus datos')" "$HOME/out" && reject; grep -q '^open ' "$HOME/calls" && reject ;;
    appbar) grep -q '^osascript -e quit app' "$HOME/calls" && [[ -f $HOME/caskdone ]] && foo_running || reject
            # El log guarda cada consulta con su código y su salida; brew update (acción) no se repite
            log=$(print -r -- $HOME/Library/Logs/macupdate/macupdate-*.log(om[1]))
            grep -q -- "--- $(tt consulta): brew outdated --verbose --cask ($(tt código) 0) ---" "$log" && grep -q -- 'foo (1.0) != 2.0' "$log" || reject
            grep -q -- "--- $(tt consulta): brew update" "$log" && reject
            grep -q -- "--- $(tt consulta): brew info --cask --json=v2 foo ($(tt código) 0) ---" "$log" || reject
            grep -q "$(tt 'barra de menús')" "$HOME/out" && ! grep -q "$(tt 'guarda tus datos')" "$HOME/out" || reject ;;
    # Primer plano sin terminal: no se cierra ni se actualiza
    appfgno|appfgsay_no) grep -q '^osascript -e quit app' "$HOME/calls" && reject; [[ ! -f $HOME/caskdone ]] && foo_running || reject
            grep -q "$(tt 'omitida: Foo está abierta')" "$HOME/out" || reject
            [[ $scenario == appfgno ]] || grep -q "$(tt 'guarda tus datos')" "$HOME/out" || reject ;;
    # Primer plano con terminal y «s»: pregunta, cierra, actualiza y reabre
    appfgyes) grep -q "$(tt 'guarda tus datos')" "$HOME/out" && grep -q '^osascript -e quit app' "$HOME/calls" || reject
            [[ -f $HOME/caskdone ]] && foo_running && grep -q "$(tt 'reabierta')" "$HOME/out" || reject ;;
    # No se cierra a tiempo: no se fuerza ni se actualiza
    appstuck) [[ ! -f $HOME/caskdone ]] && foo_running && grep -q "$(tt 'no se ha cerrado')" "$HOME/out" || reject ;;
    # Cerrada: se actualiza sin cerrar ni abrir nada
    appclosed) [[ -f $HOME/caskdone ]] && ! foo_running || reject; grep -Eq '^(osascript -e quit|open )' "$HOME/calls" && reject ;;
    # Un cask que sale en las dos consultas (normal y greedy) se actualiza una sola vez
    dup) [[ $(grep -c '^brew upgrade --cask' "$HOME/calls") == 1 ]] && grep -q "$(tt '1 pendiente')" "$HOME/out" && grep -q "$(tt 'Actualizado ahora (1)')" "$HOME/out" || reject ;;
    # mas list aún sin indexar: decide la versión de la app instalada
    masindex) grep -q "$(tt 'Actualizado ahora (1)')" "$HOME/out" && ! grep -q "$(tt 'sin confirmar')" "$HOME/out" || reject ;;
    masstale) grep -q "$(tt 'My App.*sin confirmar')" "$HOME/out" && ! grep -q "$(tt 'Actualizado ahora')" "$HOME/out" || reject ;;
    # Codex sin su servidor en segundo plano: ni se instala ni se avisa
    nodaemon) grep -q 'app-server' "$HOME/calls" && reject; grep -q '⚠' "$HOME/out" && reject ;;
    nomas) grep -q '^mas ' "$HOME/calls" && reject; grep -q 'brew install mas' "$HOME/out" && [[ -f $HOME/deleted ]] || reject ;;
    manual) grep -q 'upgrade --cask handmade' "$HOME/calls" && reject; grep -q "$(tt 'instálala a mano')" "$HOME/out" || reject; grep -q "$(tt 'siguen pendientes')" "$HOME/out" && reject ;;
    post|delete) grep -q "^sudo -n tmutil deletelocalsnapshots /" "$HOME/calls" || reject; grep -q "$(tt 'eliminado (')" "$HOME/out" && reject ;;
    versions|retry)
      [[ ! -f $dir/1.0.0 && -f $HOME/deleted ]] || reject
      if [[ $scenario == versions ]]; then grep -q "$(tt 'Actualizado ahora (2)')" "$HOME/out" || reject
      else [[ $(grep -c '^brew update' "$HOME/calls") == 2 ]] || reject; fi ;;
  esac
  echo "OK $scenario"
done
