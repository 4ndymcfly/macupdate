#!/bin/zsh -f
# Compila las pruebas del panel una vez y las reparte en varios procesos.
cd ${0:A:h:h} || exit 1
go vet . || exit 1
bin=$(mktemp -d); trap 'rm -f -- "$bin"/*; rmdir "$bin"' EXIT
go test -c -o "$bin/panel.test" . || exit 1
names=(${(f)"$("$bin/panel.test" -test.list '.*')"}) n=6 pids=() rc=0
for i in {1..$n}; do
  part=()
  for (( k = i; k <= $#names; k += n )); do part+=($names[k]); done
  "$bin/panel.test" -test.run "^(${(j:|:)part})\$" > "$bin/$i.out" 2>&1 & pids+=($!)
done
for i in {1..$n}; do wait $pids[i] || { rc=1; cat "$bin/$i.out"; }; done
(( rc )) || echo "OK: ${#names} pruebas del panel"
exit $rc
