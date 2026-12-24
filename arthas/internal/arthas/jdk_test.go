package arthas

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"

	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("jdkInstallScript", func() {
	var (
		jdkDir, archive string
		served          []byte
		server          *httptest.Server
	)

	ginkgo.BeforeEach(func() {
		dir := ginkgo.GinkgoT().TempDir()
		jdkDir, archive = filepath.Join(dir, "jdk"), filepath.Join(dir, "jdk.tar.gz")
		served = jdkArchive()
		server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write(served)
		}))
		ginkgo.DeferCleanup(server.Close)
	})

	run := func(sum string) (string, error) {
		out, err := exec.Command("sh", "-c", jdkInstallScript(jdkDir, archive, server.URL, sum)).CombinedOutput()
		return string(out), err
	}

	ginkgo.It("installs an archive that matches the pinned checksum", func() {
		out, err := run(fmt.Sprintf("%x", sha256.Sum256(served)))
		Expect(err).NotTo(HaveOccurred(), out)
		Expect(filepath.Join(jdkDir, "lib", "tools.jar")).To(BeARegularFile())
		Expect(archive).NotTo(BeAnExistingFile())
	})

	ginkgo.It("refuses a changed archive without unpacking it", func() {
		sum := fmt.Sprintf("%x", sha256.Sum256([]byte("the archive that was pinned")))
		out, err := run(sum)
		Expect(err).To(HaveOccurred())
		Expect(out).To(ContainSubstring("does not match its pinned checksum"))
		Expect(jdkDir).NotTo(BeAnExistingFile())
		Expect(jdkDir + ".extract").NotTo(BeAnExistingFile())
		Expect(archive).NotTo(BeAnExistingFile())
	})

	ginkgo.It("skips the download when the JDK is already installed", func() {
		Expect(os.MkdirAll(filepath.Join(jdkDir, "lib"), 0o755)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(jdkDir, "lib", "tools.jar"), nil, 0o600)).To(Succeed())
		server.Close()
		out, err := run("unused")
		Expect(err).NotTo(HaveOccurred(), out)
	})
})

func jdkArchive() []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	content := []byte("tools")
	Expect(tw.WriteHeader(&tar.Header{Name: "jdk8u0-b00/lib/tools.jar", Mode: 0o644, Size: int64(len(content))})).To(Succeed())
	_, err := tw.Write(content)
	Expect(err).NotTo(HaveOccurred())
	Expect(tw.Close()).To(Succeed())
	Expect(gz.Close()).To(Succeed())
	return buf.Bytes()
}
