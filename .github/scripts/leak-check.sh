#!/usr/bin/env bash
# Refuse a tree that carries a real identifier. The release sync has always run
# this check on its own output; a pull request merged on GitHub never went
# through it, and one put an organization's name into the docs. Now CI runs it.
#
# Two parts. The shapes (any uuid that is not a placeholder, anything that looks
# like a credential) are checked for everyone. The known names are private, so
# they come from the LEAK_WORDS secret, space separated; a pull request from a
# fork has no secrets, and gets the shape checks only.
set -uo pipefail

leaks=0
if [ -n "${LEAK_WORDS:-}" ]; then
  set -f # the words are split on spaces, never expanded as file patterns
  for bad in $LEAK_WORDS; do
    # Two deliberate exceptions: the repository's own address, and the LICENSE,
    # which names its copyright holder on purpose. Only where, never what: the
    # log is public. Each word is a literal string, not a pattern.
    hits=$(grep -rIn --exclude-dir=.git --exclude=LICENSE -i -F -- "$bad" . \
      | grep -v 'github.com/bogdan-alexandrescu/claudeswitch' | cut -d: -f1,2 || true)
    if [ -n "$hits" ]; then
      echo "::error::a private name appears at:"; echo "$hits"; leaks=1
    fi
    # And in a file's own path, which the search above does not read.
    paths=$(git ls-files | grep -i -F -n -- "$bad" | cut -d: -f1 || true)
    if [ -n "$paths" ]; then
      echo "::error::a private name appears in the path of tracked file number(s): $(echo $paths)"; leaks=1
    fi
  done
  set +f
else
  echo "::notice::LEAK_WORDS is not available here (a fork's pull request); checking shapes only"
fi

if grep -rIhoE '[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}' --exclude-dir=.git . \
   | grep -vE '^(1{8}-1{4}|2{8}-2{4}|3{8}-3{4}|4{8}-4{4}|a{8}-a{4}|b{8}-b{4}|c{8}-c{4})' \
   | grep -v '9d1c250a-e61b-44d9-88ed-5944d1962f5e' | sort -u | grep .; then
  echo "::error::unrecognised uuid above: use a placeholder (11111111-1111-..., aaaaaaaa-aaaa-...)"; leaks=1
fi
# The key prefix is spelt in two halves so this file does not match itself.
key='sk-a'; key="${key}nt-"
if grep -rInE "$key"'|sk-[A-Za-z0-9]{20}|ey[A-Za-z0-9_-]{30,}\.' --exclude-dir=.git . | cut -d: -f1,2 | grep .; then
  echo "::error::credential-shaped string at the places above"; leaks=1
fi
exit "$leaks"
