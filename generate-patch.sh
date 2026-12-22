#!/bin/sh
# Generate awg-openbsd.patch from current src/ files.
# Run before commit/push to keep the patch in sync with sources.
#
#   sh generate-patch.sh          regenerate awg-openbsd.patch
#   sh generate-patch.sh --check  exit 1 if the committed patch is stale
#
# The patch is the documented way to apply the driver to a source tree, so a
# stale one silently ships an older driver than src/.

set -e

REPODIR=$(dirname "$(readlink -f "$0")")
OUT="$REPODIR/awg-openbsd.patch"
TAB="$(printf '\t')"

patch_file() {
    local src="$1" dst_name="$2"
    local ts rc tmp
    [ -f "$src" ] || { echo "generate-patch: missing source $src" >&2; exit 1; }
    ts=$(date '+%a %b %e %T %Y')
    tmp=$(mktemp "${TMPDIR:-/tmp}/awgdiff.XXXXXX") || exit 1
    # diff exits 0 (same) or 1 (differ) for a good run; >1 means trouble.
    # The pipeline used to hide that behind awk's status (R4-03).
    rc=0; diff -u /dev/null "$src" > "$tmp" || rc=$?
    [ "$rc" -le 1 ] || { echo "generate-patch: diff of $src failed (rc $rc)" >&2; rm -f "$tmp"; exit 1; }
    awk -v ts="$ts" -v name="$dst_name" \
        'NR==1 { print "--- /dev/null" "\t" ts; next }
         NR==2 { print "+++ " name "\t" ts; next }
         { print }' "$tmp" || { echo "generate-patch: awk of $src failed" >&2; rm -f "$tmp"; exit 1; }
    rm -f "$tmp"
}

# Modification hunk: the pre-change upstream file is kept next to the patched
# one (kern_pledge.c.orig, conf_files.orig) so the generated hunk carries real
# context. <orig_name> defaults to <dst_name>; sys/conf/files uses the
# conventional .orig name on the --- line.
patch_modify() {   # patch_modify <orig> <patched> <dst_name> [orig_name]
    local orig="$1" patched="$2" dst_name="$3" orig_name="${4:-$3}"
    local ts rc tmp
    [ -f "$orig" ] || { echo "generate-patch: missing baseline $orig" >&2; exit 1; }
    [ -f "$patched" ] || { echo "generate-patch: missing patched $patched" >&2; exit 1; }
    ts=$(date '+%a %b %e %T %Y')
    tmp=$(mktemp "${TMPDIR:-/tmp}/awgdiff.XXXXXX") || exit 1
    rc=0; diff -u "$orig" "$patched" > "$tmp" || rc=$?
    [ "$rc" -le 1 ] || { echo "generate-patch: diff of $orig vs $patched failed (rc $rc)" >&2; rm -f "$tmp"; exit 1; }
    awk -v ts="$ts" -v name="$dst_name" -v oname="$orig_name" \
        'NR==1 { print "--- " oname "	" ts; next }
         NR==2 { print "+++ " name "	" ts; next }
         { print }' "$tmp" || { echo "generate-patch: awk of $orig failed" >&2; rm -f "$tmp"; exit 1; }
    rm -f "$tmp"
}

emit() {	# emit <output-file>
    local out="$1"
    : > "$out"
    patch_file "$REPODIR/src/if_awg.h"     "sys/net/if_awg.h"      >> "$out"
    printf '\n'                                                       >> "$out"
    patch_file "$REPODIR/src/if_awg.c"     "sys/net/if_awg.c"      >> "$out"
    printf '\n'                                                       >> "$out"
    patch_file "$REPODIR/src/awg_noise.h"  "sys/net/awg_noise.h"   >> "$out"
    printf '\n'                                                       >> "$out"
    patch_file "$REPODIR/src/awg_noise.c"  "sys/net/awg_noise.c"   >> "$out"
    printf '\n'                                                       >> "$out"

    # sys/conf/files: a real unified diff against the tracked OpenBSD 8.0
    # baseline (src/conf_files.orig), so `patch -p0` applies it like the other
    # sections. The patched side is src/conf_files.
    patch_modify "$REPODIR/src/conf_files.orig" \
                 "$REPODIR/src/conf_files" \
                 "sys/conf/files" "sys/conf/files.orig" >> "$out"
    printf '\n'                                                       >> "$out"

    # sys/kern/kern_pledge.c: stock OpenBSD does not name SIOCSAWG (223) or
    # SIOCGAWG (224) in the PLEDGE_INET ioctl group, so a pledged management
    # tool is SIGABRTed by the kernel. The hunk adds both cases (and the
    # header that declares them) — see docs/SECURITY-AUDIT.md AWG-038.
    patch_modify "$REPODIR/src/kern_pledge.c.orig" \
                 "$REPODIR/src/kern_pledge.c" \
                 "sys/kern/kern_pledge.c" >> "$out"
}

# Compare two patch files ignoring the embedded timestamps.
same_content() {
    local a=$1 b=$2
    awk -F'\t' '/^(---|\+\+\+) /{print $1; next} {print}' "$a" > "$a.norm"
    awk -F'\t' '/^(---|\+\+\+) /{print $1; next} {print}' "$b" > "$b.norm"
    cmp -s "$a.norm" "$b.norm"
    local rc=$?
    rm -f "$a.norm" "$b.norm"
    return $rc
}

if [ "$1" = "--check" ]; then
    tmpdir=$(mktemp -d "${TMPDIR:-/tmp}/awgpatch.XXXXXX")
    trap 'rm -rf "$tmpdir"' EXIT HUP INT TERM
    tmp="$tmpdir/awg-openbsd.patch"
    emit "$tmp"
    if ! same_content "$tmp" "$OUT"; then
        echo "awg-openbsd.patch is STALE — run: sh generate-patch.sh" >&2
        exit 1
    fi
    # Applicability gate: the committed patch must apply with patch -p0 to a
    # small tree carrying the tracked baselines. A pseudo-diff section fails
    # here instead of silently being skipped by patch(1).
    mkdir -p "$tmpdir/tree/sys/conf" "$tmpdir/tree/sys/kern" "$tmpdir/tree/sys/net" || exit 1
    cp "$REPODIR/src/conf_files.orig" "$tmpdir/tree/sys/conf/files" || exit 1
    cp "$REPODIR/src/kern_pledge.c.orig" "$tmpdir/tree/sys/kern/kern_pledge.c" || exit 1
    if ! ( cd "$tmpdir/tree" && patch -p0 --dry-run < "$OUT" > "$tmpdir/patch.out" 2>&1 ); then
        echo "awg-openbsd.patch does not apply with patch -p0 --dry-run:" >&2
        cat "$tmpdir/patch.out" >&2
        exit 1
    fi
    echo "awg-openbsd.patch is up to date"
    exit 0
fi

tmp=$(mktemp "$REPODIR/.awg-openbsd.patch.XXXXXX") || exit 1
trap 'rm -f "$tmp"' EXIT HUP INT TERM
emit "$tmp"
mv -f "$tmp" "$OUT"
trap - EXIT HUP INT TERM
echo "Generated $OUT ($(wc -l < "$OUT" | tr -d ' ') lines)"
