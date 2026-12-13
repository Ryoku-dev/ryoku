package apprelease

import (
	"crypto/sha256"
	"debug/buildinfo"
	"debug/elf"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"ryoku-cli/internal/sys"
)

// Only the old deploy.sh copied these files to the account. Compare exact
// shipped bytes so editing a launcher, wrapper or icon opts it out of cleanup.
// e1cc8e0e8 shipped Chromium. aab8323dd built Tauri from the pinned commit.
const tunesBuild = "7f9feedfa406516a4b4c712448af124592557f9c"

var tunesAssets = map[string][]string{
	"applications/ryotunes.desktop":            {"a994c396f1820703acb0c25a09ce85a583be83381dab6256b2f719038ae79bee", "81637879a31dd41c0eed6e5ad4b2a9146f2aeb40b1254da7051fd124e32c44a7"},
	"icons/hicolor/scalable/apps/ryotunes.svg": {"df4f669dedd70712ca015d1696040b4634d1128d7991aff91550a04b50ddf29f"},
	"icons/hicolor/32x32/apps/ryotunes.png":    {"e9152196b01f90540b3f05482e7ba06faf1e056ab92db7bb55c4699677f79df3"},
	"icons/hicolor/64x64/apps/ryotunes.png":    {"ffbe360deb4f1bf3d692ecf2380abe02871da3902598a19dc6bbd37799839dc1"},
	"icons/hicolor/128x128/apps/ryotunes.png":  {"3b8911bc6bbce8f99d8df8576ac8b38ea2ff4a9529cca9b99370c3b3388086e6"},
	"icons/hicolor/256x256/apps/ryotunes.png":  {"c0ce2c5385d6b6146b99084b008ad5ffbb5ce39cac43970ed44dfae0beb6068b"},
	"icons/hicolor/512x512/apps/ryotunes.png":  {"63ac5d6121dd6c0f3cb8d6636cee12ebb5ff72e3c471b905834474925b9787cd"},
}

// The Quickshell Ryoport builds up to 965829eee used ryovm.desktop. A
// customized copy can have the same Exec and still be an intentional override.
var portLaunchers = map[string][]string{
	"applications/ryovm.desktop": {
		"dd43003e1fdaaa95619c0ce84e6d023bfb39aa8882a58f092fe92c9227eb69c9", // 67d1a24f0
		"95ebc44d82c80c708fc78c6eff089b6ea8716cbc18a3c0bde9a70a561f85a370", // d79f72afd
		"17e927cbbb6f28fcfac242f61038ad42cf9b53b253292c141bea2f7c67ce03a8", // d2e707d3a
	},
	"bin/ryoport": {
		"a554bcb9bcedede8aadbcd9b224875ab6d82e946f98864ea8c66bc22b5511fcb", // bb177d2b1
	},
	"bin/ryovm": {
		"14e8a5a4d0556b5c64f9db6a68c98de4518f4abe20b6cbebe221f399310ce920", // 365c75563
		"7dafedcabf77deb69f78ba478c596028a35b0a9194fab4f7bbd51075cddc2bdb", // 4950be144
		"e563ed0c8e1ad850838f4eb3a9d421f88cebc1466eee2490ca0a81d28402f857", // 67d1a24f0
		"5d8b597db1f0573ba1b9fc3fc75438376ac492ee71569f9976cf3b57df3f288b", // bb177d2b1
		"9bf0e9f6548dff1ccdc1639ce6ab13e77acb9b956182a5da5c95f2aab1085077", // d79f72afd
		"32f80612cf0aa48537dc18058a3f54e7fa471c3779c43a09cd5df9100be23d3f", // beac9443e
		"af30da1a94ed8a1174d4d9375ccf98602aa2ccd69b2008eea9687aa8c26904de", // 4455d0648
		"716c6d2adc73e784fbb69e4d4e9faee71cf3b53ec235a0547c1559f25876311f", // b0215cb93
		"6a3c328e9612fd1184fc02df6d19674d04c31e4ab9dccdcd06f0b48b741f446f", // 18b9bc1f9
		"0e58e99235ac6100b22de1bd87136b60a77e75b636296e44efc91fadc4e6ef56", // e598b686b
		"ba157c4319315927e077a995c898f748a4a028cc3efd60914b42106bc6ef5137", // 73ed09eb1
		"9f2adab6bc6668f017bc823b8af022a4f6c12ba154171358ebf4ce1778d77c04", // b00667f01
		"b6530d9d69f07b806257dac8ab5c5fb6c8c6bea342fd1c6a534b4ca094be5496", // d0753fbbf
		"7913ce97454f49771a3d0cdfb8d2939f29322261284952299c4b34b10567057a", // be0b39b01
		"f204c6c14f57c57ac20d19acf17bc97a703d7fa7418f36ed96289a4220f16bda", // 676dd8ef6
		"95a55eedcbcc4e1f37cf4cb59336c7d77484f6171e75e28db613c95b6fb682b7", // 3ca5a8201
		"319bfe91f187af7d1afeb4d510e15236b47dd1d84f22e945b7d63e23dd612d9f", // 3090d933c
		"606387e860559d56d673533e89972bdb1bfa0cdc42d6eb5e95a9632981ac806f", // d2e707d3a
	},
}

func matchesShipped(path string, digests []string) bool {
	stat, err := os.Lstat(path)
	if err != nil || !stat.Mode().IsRegular() || stat.Size() > 2<<20 {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	sum := sha256.New()
	if _, err = io.Copy(sum, io.LimitReader(f, 2<<20)); err != nil {
		return false
	}
	return slices.Contains(digests, hex.EncodeToString(sum.Sum(nil)))
}

func legacyTunes(dataDirs []string) []string {
	var files, stamps []string
	for _, data := range dataDirs {
		for name, hashes := range tunesAssets {
			path := filepath.Join(data, name)
			if matchesShipped(path, hashes) {
				files = append(files, path)
			}
		}
		path := filepath.Join(data, "ryoku", "ryotunes.commit")
		if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() && info.Size() <= 41 {
			if body, err := os.ReadFile(path); err == nil && strings.TrimSpace(string(body)) == tunesBuild {
				stamps = append(stamps, path)
			}
		}
	}
	bin := filepath.Join(sys.Home(), ".local/bin/ryotunes")
	if matchesShipped(bin, []string{"1f8962ae6d3c8a05723a0ccb44a7492241165f33d31ee84975f546103aafc1a5"}) {
		return append(files, bin)
	}
	// A stale stamp alone cannot identify a developer's later replacement.
	if len(stamps) > 0 && tauriBuild(bin) {
		files = append(files, bin)
		files = append(files, stamps...)
	}
	return files
}

func tauriBuild(bin string) bool {
	info, err := os.Lstat(bin)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
		return false
	}
	f, err := elf.Open(bin)
	if err != nil {
		return false
	}
	defer f.Close()
	libs, err := f.ImportedLibraries()
	return err == nil && slices.ContainsFunc(libs, func(lib string) bool { return strings.HasPrefix(lib, "libwebkit2gtk-4.1.so") })
}

func legacyPort(dataDirs []string) []string {
	var files []string
	for name, hashes := range portLaunchers {
		roots := dataDirs
		if strings.HasPrefix(name, "bin/") {
			roots = []string{filepath.Join(sys.Home(), ".local")}
		}
		for _, root := range roots {
			path := filepath.Join(root, name)
			if matchesShipped(path, hashes) {
				files = append(files, path)
			}
		}
	}
	// The three Go helpers were compiled on each machine, with the module
	// path as their command name. Never execute an account binary to identify it.
	for _, name := range []string{"ryovm-fetch", "ryovm-mon", "ryossh"} {
		path := filepath.Join(sys.Home(), ".local/bin", name)
		if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() {
			if build, err := buildinfo.ReadFile(path); err == nil && build.Main.Path == name && build.Path == name {
				files = append(files, path)
			}
		}
	}
	return files
}
