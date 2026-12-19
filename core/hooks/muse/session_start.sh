#!/bin/sh
exec sh "$(dirname -- "$0")/../legion-hook" muse session_start "$@"
