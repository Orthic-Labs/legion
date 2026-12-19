#!/bin/sh
exec sh "$(dirname -- "$0")/../legion-hook" muse subagent_start "$@"
