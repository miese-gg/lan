#!/bin/sh
# Prints the version of hub and client, taken from the newest Git tag:
#   0.1.2         exactly the commit with the tag v0.1.2
#   0.1.3-dev.5   five commits later. That is higher than 0.1.2, but lower than 0.1.3
#   0.1.3-dev.0   the tagged commit with changes that are not committed
#   0.0.0-dev     there is no Git or no tag
# With --committed, changes that are not committed do not count. Docker needs that, because it gets only
# some of the files.
cd "$(dirname "$0")" || exit
dirty=--dirty
[ "${1:-}" != --committed ] || dirty=
described=$(git describe --tags --match 'v[0-9]*' --long $dirty 2>/dev/null) || { echo 0.0.0-dev; exit; }
clean=${described%-dirty}
rest=${clean%-g*} # without the ID of the commit
commits=${rest##*-}
tag=${rest%-*}
version=${tag#v}
if [ "$commits" = 0 ] && [ "$clean" = "$described" ]; then
  echo "$version"
  exit
fi
case $version in
*-*) echo "$version.dev.$commits" ;; # after a preview such as 0.2.0-rc.1
*) echo "${version%.*}.$((${version##*.} + 1))-dev.$commits" ;;
esac
