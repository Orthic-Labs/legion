#!/bin/sh
exec sh "$(dirname -- "$0")/../legion-hook" muse post_tool "$@"
