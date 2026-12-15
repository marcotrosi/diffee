# runs the commands of the demo recording, call it from anywhere: ./demo/demo.sh
# needs: diffee (the current version) and pv in the PATH
cd "$(dirname "$0")" || exit 1

type_and_run_all() {
  local cmds=("$@")
  for cmd in "${cmds[@]}"; do
    clear
    printf '>> '
    printf '%s' "$cmd" | pv -qL 7
    echo
    sleep 1
    eval "$cmd"
    sleep 3
  done
}

commands=(
  "diffee left right --same"
  "diffee left right --diff"
  "diffee left right --content --info --swap"
  "diffee left right --size --info --files --no-orphans"
  "diffee left right --orphans"
  "diffee left right --plain --files --right-orphans --swap --single-quotes | xargs -L 1 echo cp"
)

type_and_run_all "${commands[@]}"

