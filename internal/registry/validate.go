package registry

import (
	"regexp"
	"strings"
)

var (
	// From the portal: 3-40 characters, lowercase letters, digits, hyphens.
	registryNameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,38}[a-z0-9]$`)
	boxNameRE      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)
	// Vagrant parses versions with Gem::Version.
	versionRE      = regexp.MustCompile(`^[0-9]+(\.[0-9A-Za-z]+)*$`)
	providerNameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
	archRE         = regexp.MustCompile(`^[a-z0-9][a-z0-9_]{0,31}$`)
	orgNameRE      = registryNameRE
)

func validRegistryName(s string) error {
	if !registryNameRE.MatchString(s) {
		return errf(CodeInvalid, "registry name %q must be 3-40 characters of lowercase letters, digits and hyphens", s)
	}
	return nil
}

func ValidOrgName(s string) error {
	if !orgNameRE.MatchString(s) {
		return errf(CodeInvalid, "name %q must be 3-40 characters of lowercase letters, digits and hyphens", s)
	}
	return nil
}

func validBoxName(s string) error {
	if !boxNameRE.MatchString(s) {
		return errf(CodeInvalid, "box name %q may contain letters, digits, '.', '_' and '-'", s)
	}
	return nil
}

func validVersion(s string) error {
	if !versionRE.MatchString(s) {
		return errf(CodeInvalid, "version %q must look like 1.2.3 (digits and dot-separated parts)", s)
	}
	return nil
}

func validProvider(s string) error {
	if !providerNameRE.MatchString(s) {
		return errf(CodeInvalid, "provider name %q may contain lowercase letters, digits, '_' and '-'", s)
	}
	return nil
}

func validArch(s string) error {
	if !archRE.MatchString(s) {
		return errf(CodeInvalid, "architecture %q may contain lowercase letters, digits and '_'", s)
	}
	return nil
}

var checksumTypes = map[string]string{
	"": "", "unset": "", "none": "",
	"md5": "md5", "sha1": "sha1", "sha256": "sha256", "sha384": "sha384", "sha512": "sha512",
}

// NormChecksumType returns the lowercase form Vagrant expects in metadata.
func NormChecksumType(s string) (string, error) {
	v, ok := checksumTypes[strings.ToLower(s)]
	if !ok {
		return "", errf(CodeInvalid, "unsupported checksum type %q", s)
	}
	return v, nil
}
