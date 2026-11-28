package main

import (
	"fmt"
	"io"
	"os"
)

// The scripts complete task names live via `slotr list --names`, for both
// `slotr <tab>` and `slotr run <tab>`.

const zshCompletion = `#compdef slotr
# Tasks and slotr's own commands are separate groups (tasks on top, in file order); zsh only separates groups when group-name is set.
zstyle ':completion:*:*:slotr:*' group-name ''
zstyle ':completion:*:*:slotr:*' group-order tasks commands
_slotr_group() {
  local group=$1 label=$2; shift 2
  local -a names disp
  local item name w=0 expl
  for item in "$@"; do
    name=${item%%$'\t'*}
    (( $#name > w )) && w=$#name
  done
  for item in "$@"; do
    name=${item%%$'\t'*}
    names+=("$name")
    disp+=("${(r:w:)name}  ${item#*$'\t'}")
  done
  _description -V $group expl $label
  compadd "$expl[@]" -d disp -- $names
}

_slotr() {
  local -a subs tasks
  local line
  subs=(
    $'run\trun a task'
    $'list\tlist tasks'
    $'init\tscaffold slotr.toml'
    $'edit\topen slotr.toml in $EDITOR'
    $'doctor\tshow detected config and launchers'
    $'help\tshow usage'
    $'completions\tprint a completion script'
  )
  _arguments -C \
    '--file=[current file]:file:_files' \
    '--stdin[read the unsaved buffer of --file from stdin]' \
    '--buffer-file=[like --stdin, from a file]:file:_files' \
    '*--set=[preset a placeholder]:NAME=VALUE:' \
    '--via=[where to run]:launcher:(auto inline panel nvim rex kitty)' \
    '--pause[wait for Enter after the task]' \
    '--json[JSON output (list)]' \
    '--names[task names only (list)]' \
    '1: :->first' \
    '*: :->rest'
  local file=${opt_args[--file]}
  case $state in
    first|rest)
      if [[ $state == first || $words[2] == run ]]; then
        tasks=("${(@f)$(slotr list ${file:+--file $file} 2>/dev/null)}")
        tasks=(${tasks:#})
        (( $#tasks )) && _slotr_group tasks task "${tasks[@]}"
      fi
      if [[ $state == first ]]; then
        _slotr_group commands command "${subs[@]}"
      elif [[ $words[2] == completions ]]; then
        compadd bash zsh fish
      fi
      ;;
  esac
}
if [[ $funcstack[1] == _slotr ]]; then
  _slotr "$@"
else
  compdef _slotr slotr
fi
`

const bashCompletion = `_slotr() {
  local cur prev w i first="" npos=0 file=""
  cur=${COMP_WORDS[COMP_CWORD]}
  prev=${COMP_WORDS[COMP_CWORD-1]}
  COMPREPLY=()
  case $prev in
    --via) COMPREPLY=($(compgen -W "auto inline panel nvim rex kitty" -- "$cur")); return ;;
    --file|--buffer-file)
      COMPREPLY=($(compgen -f -- "$cur"))
      type compopt >/dev/null 2>&1 && compopt -o filenames
      return ;;
    --set) return ;;
  esac
  if [[ $cur == -* ]]; then
    COMPREPLY=($(compgen -W "--file --stdin --buffer-file --set --via --pause --json --names" -- "$cur"))
    return
  fi
  for ((i = 1; i < COMP_CWORD; i++)); do
    w=${COMP_WORDS[i]}
    case $w in
      --file) file=${COMP_WORDS[i+1]}; ((i++)) ;;
      --buffer-file|--via|--set) ((i++)) ;;
      -*) ;;
      *) ((npos++)); [[ $npos == 1 ]] && first=$w ;;
    esac
  done
  if [[ $first == completions && $npos == 1 ]]; then
    COMPREPLY=($(compgen -W "bash zsh fish" -- "$cur"))
    return
  fi
  if [[ $npos == 0 || ( $first == run && $npos == 1 ) ]]; then
    local name q
    while IFS= read -r name; do
      [[ -n $name && $name == "$cur"* ]] || continue
      printf -v q '%q' "$name"
      COMPREPLY+=("$q")
    done < <(slotr list --names ${file:+--file "$file"} 2>/dev/null)
    if [[ $npos == 0 ]]; then
      COMPREPLY+=($(compgen -W "run list init edit doctor help completions" -- "$cur"))
    fi
  fi
}
complete -F _slotr slotr
`

const fishCompletion = `function __slotr_positionals
    set -l toks (commandline -opc)
    set -e toks[1]
    set -l skip 0
    for t in $toks
        if test $skip = 1
            set skip 0
            continue
        end
        switch $t
            case --file --buffer-file --via --set
                set skip 1
            case '-*'
            case '*'
                echo $t
        end
    end
end

function __slotr_file
    set -l toks (commandline -opc)
    for i in (seq 2 (count $toks))
        if test "$toks[$i]" = --file; and set -q toks[(math $i + 1)]
            echo $toks[(math $i + 1)]
        end
    end
end

function __slotr_tasks
    set -l f (__slotr_file)
    if test -n "$f"
        slotr list --names --file $f 2>/dev/null
    else
        slotr list --names 2>/dev/null
    end
end

function __slotr_wants_task
    set -l pos (__slotr_positionals)
    test (count $pos) -eq 0; and return 0
    test (count $pos) -eq 1; and test "$pos[1]" = run
end

function __slotr_wants_sub
    test (count (__slotr_positionals)) -eq 0
end

function __slotr_wants_shell
    set -l pos (__slotr_positionals)
    test (count $pos) -eq 1; and test "$pos[1]" = completions
end

complete -c slotr -f
complete -c slotr -n __slotr_wants_task -a '(__slotr_tasks)' -d task
complete -c slotr -n __slotr_wants_sub -a 'run list init edit doctor help completions'
complete -c slotr -n __slotr_wants_shell -a 'bash zsh fish'
complete -c slotr -l file -r -F -d 'current file'
complete -c slotr -l stdin -d 'read the unsaved buffer of --file from stdin'
complete -c slotr -l buffer-file -r -F -d 'like --stdin, from a file'
complete -c slotr -l set -x -d 'preset a placeholder NAME=VALUE'
complete -c slotr -l via -x -a 'auto inline panel nvim rex kitty' -d 'where to run'
complete -c slotr -l pause -d 'wait for Enter after the task'
complete -c slotr -l json -d 'JSON output (list)'
complete -c slotr -l names -d 'task names only (list)'
`

func cmdCompletions(o *options) int {
	if len(o.args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: slotr completions bash|zsh|fish")
		return 2
	}
	switch o.args[0] {
	case "zsh":
		io.WriteString(os.Stdout, zshCompletion)
	case "bash":
		io.WriteString(os.Stdout, bashCompletion)
	case "fish":
		io.WriteString(os.Stdout, fishCompletion)
	default:
		fmt.Fprintf(os.Stderr, "slotr: unsupported shell %q (bash, zsh, fish)\n", o.args[0])
		return 2
	}
	return 0
}
