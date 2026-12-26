#!/bin/zsh -f
# Todas las pruebas: panel y script, en español y en inglés, en paralelo.
# No toca nada del sistema: brew, mas, sudo y los demás son simulados.
cd ${0:A:h} || exit 1
all=(${=$(sed -nE 's/^for scenario in \$\{=SCENARIOS:-(.*)\}; do$/\1/p' check.zsh)})
(( $#all )) || { echo "No encuentro los escenarios"; exit 1; }
out=$(mktemp -d); trap 'rm -f -- "$out"/*; rmdir "$out"' EXIT
n=8 pids=() names=() rc=0
for lang in es en; do
  for i in {1..$n}; do
    part=(); for (( k = i; k <= $#all; k += n )); do part+=($all[k]); done
    SCENARIOS="$part" TEST_LANG=$lang zsh -f check.zsh > "$out/$lang$i" 2>&1 & pids+=($!) names+=($lang$i)
  done
done
zsh -f go.zsh || rc=1
for i in {1..$#pids}; do wait $pids[i] || { rc=1; echo "--- $names[i]"; tail -n 60 "$out/$names[i]"; }; done
echo "Script: $(cat "$out"/* | grep -c '^OK ') de $(( $#all * 2 )) escenarios correctos"
exit $rc
