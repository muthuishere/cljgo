#!/usr/bin/env bash
# s82 — build the C core. Host by default; cross-compile checks on request.
#
#   ./build.sh            host build + run the benchmark
#   ./build.sh cross      also verify it compiles for iOS + Android
set -euo pipefail
cd "$(dirname "$0")"

GC_PREFIX=${GC_PREFIX:-/opt/homebrew}
OUT=.build
mkdir -p "$OUT"

echo "== host (macOS arm64) =="
clang -O2 -std=c11 -Wall -Wextra -Wno-unused-parameter \
  -I"$GC_PREFIX/include" \
  -o "$OUT/bench" cljg.c bench.c \
  -L"$GC_PREFIX/lib" -lgc
echo "built $OUT/bench"

if [ "${1:-}" = "cross" ]; then
  # Cross-compile CHECKS only: -c, no link. Boehm is not cross-built here, so
  # these prove the core's C is portable, not that the GC links. Naming that
  # exclusion matters — an unqualified "it builds for mobile" would be false.
  echo
  echo "== cross-compile checks (compile only, no Boehm link) =="

  NDK=${NDK:-$HOME/Library/Android/sdk/ndk/android-ndk-r29}
  ACLANG="$NDK/toolchains/llvm/prebuilt/darwin-x86_64/bin/clang"
  if [ -x "$ACLANG" ]; then
    "$ACLANG" --target=aarch64-linux-android29 -O2 -std=c11 -c \
      -I"$GC_PREFIX/include" -o "$OUT/cljg-android.o" cljg.c
    echo "  android aarch64: OK"
  else
    echo "  android: NDK not found at $NDK — skipped"
  fi

  xcrun --sdk iphoneos clang -target arm64-apple-ios18.0 -O2 -std=c11 -c \
    -I"$GC_PREFIX/include" -o "$OUT/cljg-ios.o" cljg.c
  echo "  ios arm64:       OK"

  xcrun --sdk iphonesimulator clang -target arm64-apple-ios18.0-simulator -O2 -std=c11 -c \
    -I"$GC_PREFIX/include" -o "$OUT/cljg-iossim.o" cljg.c
  echo "  ios simulator:   OK"

  echo
  echo "  sizes (object, unstripped):"
  for f in "$OUT"/cljg-*.o; do printf "    %-28s %8d bytes\n" "$(basename "$f")" "$(stat -f%z "$f")"; done
fi
