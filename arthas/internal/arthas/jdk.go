package arthas

import (
	"context"
	"fmt"

	"k8s.io/client-go/rest"
)

const (
	// SideloadedJDKPath is where we drop the downloaded Temurin JDK inside
	// the target pod. Lives only as long as the pod does (intentionally;
	// a pod restart means re-download, which is fine for debug workflows).
	// It names the release, so a JDK that an earlier plugin version left in
	// /tmp/jdk without checking it is never reused.
	SideloadedJDKPath = "/tmp/jdk8u514-b01"

	// JDKArchivePath is the tarball staging location inside the pod.
	JDKArchivePath = "/tmp/jdk8u514-b01.tar.gz"

	// jdk8URL and jdk8SHA256 pin the Linux/x64 Temurin JDK 8 that is
	// side-loaded. Change them together, and SideloadedJDKPath with them.
	jdk8URL    = "https://github.com/adoptium/temurin8-binaries/releases/download/jdk8u514-b01/OpenJDK8U-jdk_x64_linux_hotspot_8u514b01.tar.gz"
	jdk8SHA256 = "27eda854481d20806d918b30cdd417c6bed4fd15882e24f3595dc8ae7fb5d095"
)

// ensureJDK downloads the pinned JDK 8 into the pod at SideloadedJDKPath when
// the existing runtime lacks tools.jar. Returns the path to use as JAVA_HOME
// (empty string when no side-load was needed).
//
// Idempotent: if SideloadedJDKPath already holds tools.jar we skip the download.
// Fails loud (no silent fallback) when curl/wget or sha256sum are missing, the
// download fails, the archive does not match its pinned checksum, or the
// extracted tree lacks tools.jar (CW-2).
func ensureJDK(ctx context.Context, restCfg *rest.Config, opts StartOptions, info JavaInfo) (string, error) {
	if !info.NeedsJDK() {
		return "", nil
	}
	script := jdkInstallScript(SideloadedJDKPath, JDKArchivePath, jdk8URL, jdk8SHA256)
	if err := execSh(ctx, restCfg, opts, script); err != nil {
		return "", fmt.Errorf("ensure JDK: %w", err)
	}
	return SideloadedJDKPath, nil
}

// jdkInstallScript returns the shell script that downloads the JDK archive at
// url, checks it against sha256 and unpacks it into jdkDir.
func jdkInstallScript(jdkDir, archive, url, sha256 string) string {
	return fmt.Sprintf(`set -e
JDK_DIR=%[1]s
ARCHIVE=%[2]s
EXTRACT_DIR=%[1]s.extract
URL=%[3]q
SHA256=%[4]s

if [ -f "$JDK_DIR/lib/tools.jar" ]; then
  exit 0
fi

if ! command -v sha256sum >/dev/null 2>&1; then
  echo "sha256sum is not available; cannot verify the JDK download" >&2
  exit 127
fi

# Fetch the tarball. GitHub returns 302 -> CDN; curl -L follows.
if command -v curl >/dev/null 2>&1; then
  curl -fsSL "$URL" -o "$ARCHIVE"
elif command -v wget >/dev/null 2>&1; then
  wget -q "$URL" -O "$ARCHIVE"
else
  echo "neither curl nor wget available; cannot download JDK" >&2
  exit 127
fi

# Nothing is unpacked or run before the archive matches its pinned checksum.
if ! echo "$SHA256  $ARCHIVE" | sha256sum -c - >/dev/null 2>&1; then
  rm -f "$ARCHIVE"
  echo "JDK archive from $URL does not match its pinned checksum" >&2
  exit 1
fi

# Extract into a scratch dir then move into the stable path so partial
# extractions don't leave $JDK_DIR half-populated.
rm -rf "$JDK_DIR" "$EXTRACT_DIR"
mkdir -p "$EXTRACT_DIR"
if ! tar xzf "$ARCHIVE" -C "$EXTRACT_DIR"; then
  echo "failed to extract JDK tarball $ARCHIVE" >&2
  exit 1
fi

# Adoptium tarballs unpack to a single directory like jdk8u412-b08.
EXTRACTED=$(ls -1d "$EXTRACT_DIR"/*/ 2>/dev/null | head -n1)
if [ -z "$EXTRACTED" ]; then
  echo "JDK archive did not contain a top-level directory" >&2
  exit 1
fi
mv "$EXTRACTED" "$JDK_DIR"
rm -rf "$EXTRACT_DIR" "$ARCHIVE"

if [ ! -f "$JDK_DIR/lib/tools.jar" ]; then
  echo "downloaded JDK at $JDK_DIR is missing lib/tools.jar" >&2
  exit 1
fi
echo "JDK provisioned at $JDK_DIR"
`, jdkDir, archive, url, sha256)
}
