Name:           agent-browser-bin
Version:        0.45.0
Release:        1%{?dist}
Summary:        Browser automation command line that Ryoku Oni drives for full pages
License:        Apache-2.0
URL:            https://github.com/vercel-labs/agent-browser
Source0:        %{url}/releases/download/v%{version}/agent-browser-linux-musl-x64#/agent-browser-%{version}-x86_64
Source1:        %{url}/raw/v%{version}/LICENSE#/agent-browser-LICENSE
Provides:       agent-browser = %{version}
Conflicts:      agent-browser
ExclusiveArch:  x86_64
AutoReqProv:    no
%global debug_package %{nil}
# Prebuilt upstream: leave the binary exactly as released.
%global __os_install_post %{nil}

%description
agent-browser opens full pages in a Chromium-family browser over the DevTools
protocol. Ryoku Oni drives it for browser use. This package repackages the
upstream static (musl) release binary; the browser itself is not a dependency.

%prep
%setup -q -c -T
cp -p %{SOURCE1} LICENSE

%build

%install
install -Dpm0755 %{SOURCE0} %{buildroot}%{_bindir}/agent-browser

%files
%license LICENSE
%{_bindir}/agent-browser

%changelog
* Mon Dec 07 2026 Ryoku <releases@ryoku.dev> - 0.45.0-1
- Initial repackaging of the upstream agent-browser release for Ryoku Oni.
