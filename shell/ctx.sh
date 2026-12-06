# Source this file from .bashrc or .zshrc to let ctx use/clear update the current shell.

_ctx_run() {
  local ctx_binary="$1" shell_updates
  shift
  case "${1:-}" in
    use|clear)
      if shell_updates=$(command "$ctx_binary" --shell-output "$@"); then
        [[ -z "$shell_updates" ]] || eval "$shell_updates"
      else
        return $?
      fi
      ;;
    *) command "$ctx_binary" "$@" ;;
  esac
}

ctx() {
  _ctx_run "${CTX_BIN:-ctx}" "$@"
}

ctx-dev() {
  _ctx_run "${CTX_DEV_BIN:-ctx-dev}" "$@"
}
