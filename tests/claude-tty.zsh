#!/bin/zsh -f
# Integración opcional. Ejecuta el actualizador real de Claude.
[[ -t 0 ]] || { echo "Se necesita terminal"; exit 2; }
script=${0:A:h:h}/macupdate.sh
source <(sed -n '/^T() {/,/^}/p; /^bounded() {/,/^}/p; /^quiet() {/,/^}/p; /^spin_start() {/,/^}/p; /^spin_stop() {/,/^}/p' "$script")
typeset -A EN=()
ENGLISH=0 UPDATE_LIMIT=1800 HAS_TTY=1 VERBOSE=0 LOG_FILE=/dev/null SPIN_PID=""
quiet claude --bare update
rc=$?
print -r -- "Claude rc=$rc $OUT"
(( rc == 0 )) && [[ -n $OUT ]]
