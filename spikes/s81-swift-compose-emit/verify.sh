#!/usr/bin/env bash
# s81 gate: emit from the DSL, then prove the output is first-class to BOTH
# platform toolchains. Every check here is an assertion, not an inspection —
# "it looks fine" is not a result.
set -euo pipefail
cd "$(dirname "$0")"

export JAVA_HOME=${JAVA_HOME:-/opt/homebrew/opt/openjdk@17/libexec/openjdk.jdk/Contents/Home}
export ANDROID_HOME=${ANDROID_HOME:-$HOME/Library/Android/sdk}

fail=0
step() { printf '\n== %s ==\n' "$1"; }
ok()   { printf '  PASS  %s\n' "$1"; }
bad()  { printf '  FAIL  %s\n' "$1"; fail=1; }

step "1. emit"
mkdir -p emitted
(cd emitter && go build ./... && go run . \
  -in ../dsl/tasks.cljg \
  -swift ../emitted/Views.swift \
  -kotlin ../emitted/Views.kt) >/dev/null
ok "emitter ran and validated the DSL"

step "2. AnyView count in emitted Swift (must be 0)"
# Count USAGE, not text: a naive grep scores comments and reports a false
# failure. That happened while building the control on 2026-08-10.
n=$(grep -vE '^\s*(//|\*)' emitted/Views.swift | grep -c "AnyView" || true)
[ "$n" -eq 0 ] && ok "AnyView usage = 0" || bad "AnyView usage = $n (SwiftUI diffs on static view type; erasure redraws the subtree)"

step "3. stable signature set (one struct / one composable per defui)"
views=$(grep -c '^(defui' dsl/tasks.cljg || true)
structs=$(grep -c '^struct .*: View {' emitted/Views.swift || true)
comps=$(grep -c '^fun ' emitted/Views.kt || true)
[ "$structs" -eq "$views" ] && ok "swift structs = defui count ($views)" || bad "swift structs=$structs vs defui=$views"
[ "$comps" -eq "$views" ] && ok "composables  = defui count ($views)" || bad "composables=$comps vs defui=$views"

step "4. every list has an explicit key"
fe=$(grep -c 'ForEach(' emitted/Views.swift || true)
feid=$(grep -c 'ForEach(.*, id: ' emitted/Views.swift || true)
[ "$fe" -eq "$feid" ] && ok "every ForEach carries an id ($fe)" || bad "$((fe-feid)) ForEach without id"
it=$(grep -c 'items(' emitted/Views.kt || true)
itk=$(grep -c 'items(.*key = ' emitted/Views.kt || true)
[ "$it" -eq "$itk" ] && ok "every items() carries a key ($it)" || bad "$((it-itk)) items() without key"

step "5. emitted Swift compiles under Swift 6 strict concurrency"
SDK=$(xcrun --sdk iphonesimulator --show-sdk-path)
if swiftc -target arm64-apple-ios18.0-simulator -sdk "$SDK" \
     -swift-version 6 -strict-concurrency=complete \
     -typecheck control/ios/Sources/Store.swift emitted/Views.swift 2>/tmp/s81-swift.log; then
  ok "swiftc -swift-version 6 -strict-concurrency=complete"
else
  bad "swift compile failed:"; sed 's/^/        /' /tmp/s81-swift.log | head -20
fi

step "6. emitted Compose compiles"
cp control/android/app/src/main/java/dev/cljgo/s81/Store.kt \
   control/android/emitted/src/main/java/dev/cljgo/s81/
cp emitted/Views.kt control/android/emitted/src/main/java/dev/cljgo/s81/
# `clean` first, deliberately. The Compose report is written by the compiler as
# a side effect, not as a declared Gradle output — so an UP-TO-DATE compile task
# leaves the PREVIOUS run's report on disk and step 7 would assert on a stale
# file. A one-module clean is cheap; a gate that can pass on last week's data is
# not a gate.
REPORTS=control/android/emitted/build/compose_reports
rm -rf "$REPORTS"
if (cd control/android && gradle -q :emitted:clean :emitted:assembleDebug) >/tmp/s81-kt.log 2>&1; then
  ok "gradle :emitted:assembleDebug"
else
  bad "kotlin compile failed:"; grep -E '^e: ' /tmp/s81-kt.log | sed 's/^/        /' | head -20
fi

step "7. every emitted @Composable is skippable"
# Upgrades the strongest quality claim from a structural proxy (step 4 greps for
# `key =`) to a measurement: the Compose compiler itself reports, per function,
# whether recomposition can be skipped. A non-skippable composable recomposes on
# every parent recomposition regardless of whether its inputs changed — which is
# exactly the frame-budget failure the emitter exists to make impossible.
RPT="$REPORTS/emitted-composables.txt"
if [ ! -f "$RPT" ]; then
  bad "no Compose report at $RPT (composeCompiler.reportsDestination not wired?)"
else
  # Assert on the functions WE emit, by name. The report also lists composable
  # lambdas, which are never 'restartable skippable' by construction — counting
  # lines in module.json would fail forever for a reason that is not a defect.
  names=$(grep '^fun ' emitted/Views.kt | sed 's/^fun \([A-Za-z0-9_]*\).*/\1/')
  [ -z "$names" ] && bad "no emitted composables found in Views.kt"
  for n in $names; do
    line=$(grep -E "fun ([a-z0-9_.]+\.)?${n}\(" "$RPT" || true)
    if [ -z "$line" ]; then
      bad "$n absent from the Compose report"
    elif printf '%s' "$line" | grep -q 'skippable'; then
      ok "$n is skippable"
    else
      bad "$n is NOT skippable: ${line%% fun *}"
    fi
  done
  # Not a failure, but the honest reading: strong skipping (on by default since
  # Kotlin 2.0.20) makes even unstable-parameter composables skippable via
  # instance equality. Unstable params still mean equality is identity, so a
  # freshly-allocated prop defeats the skip at the CALL site. Name them.
  uns=$(grep -E '^  [a-z]' "$RPT" | grep -vE '^  (stable|unused stable) ' | sed 's/^  //' || true)
  if [ -n "$uns" ]; then
    printf '  NOTE  skippable via strong skipping only — unstable params compare by identity:\n'
    printf '%s\n' "$uns" | sed 's/^/          /'
  fi
fi

step "result"
if [ "$fail" -eq 0 ]; then echo "  ALL CHECKS PASSED"; else echo "  FAILURES ABOVE"; exit 1; fi
