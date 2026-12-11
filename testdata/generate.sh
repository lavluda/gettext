#!/bin/sh
# Rebuilds the expected files with GNU gettext (version 1.0 or later).
set -eu
cd "$(dirname "$0")"
for name in layout latin1 eucjp domains; do
	msgconv -t UTF-8 -o "$name.msgcat.po" "$name.po" 2>/dev/null
done
for name in layout latin1 eucjp; do
	msgfmt -o "$name.mo" "$name.po"
	msgunfmt -o "$name.msgunfmt.po" "$name.mo"
done
msgfmt --endianness=big -o layout.big.mo layout.po
msgfmt -o sysdep.mo sysdep.po
msgunfmt -o sysdep.msgunfmt.po sysdep.mo
