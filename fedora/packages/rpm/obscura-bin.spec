Name:           obscura-bin
Version:        0.2.8
Release:        1%{?dist}
Summary:        Light headless browser with its own engine that Ryoku Oni drives over stdio
License:        Apache-2.0
URL:            https://github.com/h4ckf0r0day/obscura
Source0:        %{url}/releases/download/v%{version}/obscura-x86_64-linux.tar.gz#/obscura-%{version}-x86_64.tar.gz
Source1:        %{url}/raw/v%{version}/LICENSE#/obscura-LICENSE
BuildRequires:  tar
BuildRequires:  gzip
Provides:       obscura = %{version}
Conflicts:      obscura
Requires:       glibc
Requires:       libgcc
Requires:       libstdc++
ExclusiveArch:  x86_64
AutoReqProv:    no
%global debug_package %{nil}
# Prebuilt upstream: leave the binaries exactly as released.
%global __os_install_post %{nil}

%description
Obscura is a headless browser for AI agents with its own engine and no Chromium.
Ryoku Oni drives it over stdio MCP, so it opens no port. This package
repackages the upstream prebuilt release (the default rendering build) and
installs both of its programs, obscura and obscura-worker.

%prep
%setup -q -c -T
%{__tar} -xzf %{SOURCE0}
cp -p %{SOURCE1} LICENSE

%build

%install
install -Dpm0755 obscura %{buildroot}%{_bindir}/obscura
install -Dpm0755 obscura-worker %{buildroot}%{_bindir}/obscura-worker

%files
%license LICENSE
%{_bindir}/obscura
%{_bindir}/obscura-worker

%changelog
* Mon Dec 07 2026 Ryoku <releases@ryoku.dev> - 0.2.8-1
- Initial repackaging of the upstream obscura release for Ryoku Oni.
