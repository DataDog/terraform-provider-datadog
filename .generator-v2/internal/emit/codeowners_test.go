package emit

import (
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/terraform-providers/terraform-provider-datadog/generator/internal/model"
)

var _ = Describe("SyncCodeowners", func() {
	var path string

	sampleCodeowners := `/*                                        @DataDog/api-reliability
/datadog/fwprovider/*_generated.go        @DataDog/api-reliability
datadog/**/*datadog_user*                 @DataDog/team-aaa
examples/**/datadog_user*                 @DataDog/team-aaa
datadog/**/*github_oidc*                  @DataDog/delegated-auth-login

# Resource-specific sweepers
datadog/tests/api_key_sweep_test.go       @DataDog/credential-management

# Usage quota
**/*usage_quota*                          @DataDog/billing-hub
`

	BeforeEach(func() {
		dir, err := os.MkdirTemp("", "codeowners-sync-*")
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(os.RemoveAll, dir)
		path = filepath.Join(dir, "CODEOWNERS")
		Expect(os.WriteFile(path, []byte(sampleCodeowners), 0o644)).To(Succeed())
	})

	read := func() string {
		b, err := os.ReadFile(path)
		Expect(err).NotTo(HaveOccurred())
		return string(b)
	}

	It("adds @DataDog/api-reliability entries for unowned resources before the sweepers anchor", func() {
		status, err := SyncCodeowners(path, []CodeownersArtifact{
			{Name: "oidc_provider", Kind: model.ArtifactKindResource},
		}, false)
		Expect(err).NotTo(HaveOccurred())
		Expect(status).To(Equal(model.ArtifactStatusUpdated))

		Expect(read()).To(Equal(`/*                                        @DataDog/api-reliability
/datadog/fwprovider/*_generated.go        @DataDog/api-reliability
datadog/**/*datadog_user*                 @DataDog/team-aaa
examples/**/datadog_user*                 @DataDog/team-aaa
datadog/**/*github_oidc*                  @DataDog/delegated-auth-login
datadog/**/*datadog_oidc_provider*                 @DataDog/api-reliability
examples/**/datadog_oidc_provider*                 @DataDog/api-reliability

# Resource-specific sweepers
datadog/tests/api_key_sweep_test.go       @DataDog/credential-management

# Usage quota
**/*usage_quota*                          @DataDog/billing-hub
`))
	})

	It("is a no-op when artifacts are already owned", func() {
		status, err := SyncCodeowners(path, []CodeownersArtifact{
			{Name: "user", Kind: model.ArtifactKindDataSource},
			{Name: "usage_quota", Kind: model.ArtifactKindResource},
			{Name: "github_oidc_identity_mapping", Kind: model.ArtifactKindResource},
		}, false)
		Expect(err).NotTo(HaveOccurred())
		Expect(status).To(Equal(model.ArtifactStatusUnchanged))
		Expect(read()).To(Equal(sampleCodeowners))
	})

	It("deduplicates resource and data source sharing the same name and is idempotent", func() {
		artifacts := []CodeownersArtifact{
			{Name: "custom_widget", Kind: model.ArtifactKindResource},
			{Name: "custom_widget", Kind: model.ArtifactKindDataSource},
		}
		status, err := SyncCodeowners(path, artifacts, false)
		Expect(err).NotTo(HaveOccurred())
		Expect(status).To(Equal(model.ArtifactStatusUpdated))

		content := read()
		Expect(content).To(ContainSubstring("datadog/**/*datadog_custom_widget*"))
		Expect(content).To(ContainSubstring("examples/**/datadog_custom_widget*"))

		status2, err := SyncCodeowners(path, artifacts, false)
		Expect(err).NotTo(HaveOccurred())
		Expect(status2).To(Equal(model.ArtifactStatusUnchanged))
		Expect(read()).To(Equal(content))
	})

	It("reports would-update in check mode without modifying disk", func() {
		status, err := SyncCodeowners(path, []CodeownersArtifact{
			{Name: "oidc_provider", Kind: model.ArtifactKindResource},
		}, true)
		Expect(err).NotTo(HaveOccurred())
		Expect(status).To(Equal(model.ArtifactStatusUpdated))
		Expect(read()).To(Equal(sampleCodeowners))
	})

	It("appends at end of file when the sweepers anchor is absent", func() {
		Expect(os.WriteFile(path, []byte("/* @DataDog/api-reliability\n"), 0o644)).To(Succeed())

		status, err := SyncCodeowners(path, []CodeownersArtifact{
			{Name: "oidc_provider", Kind: model.ArtifactKindDataSource},
		}, false)
		Expect(err).NotTo(HaveOccurred())
		Expect(status).To(Equal(model.ArtifactStatusUpdated))
		Expect(read()).To(ContainSubstring("datadog/**/*datadog_oidc_provider*                 @DataDog/api-reliability\n"))
	})
})
