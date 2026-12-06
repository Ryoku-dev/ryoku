Name:           prowl-bin
Version:        0.17.3
Release:        1%{?dist}
Summary:        Local code-intelligence engine that Ryoku Oni drives for project indexing
License:        MIT
URL:            https://github.com/neur0map/prowl
Source0:        %{url}/releases/download/v%{version}/prowl-linux-amd64
Source1:        %{url}/raw/v%{version}/LICENSE#/prowl-LICENSE
Provides:       prowl = %{version}
Obsoletes:      prowl < %{version}
Replaces:       prowl
Conflicts:      prowl
Requires:       glibc
ExclusiveArch:  x86_64
AutoReqProv:    no
%global debug_package %{nil}

%description
Prowl indexes a repository into a cited SQLite graph and answers structural code
questions. Ryoku Oni drives it to keep the user's projects indexed and report the
tokens saved. This package repackages the upstream prebuilt release binary; the
engine needs CGO and sqlite-vec, so it is not built in the Ryoku pipeline.

%install
install -Dm755 %{SOURCE0} %{buildroot}%{_bindir}/prowl
install -Dm644 %{SOURCE1} %{buildroot}%{_licensedir}/%{name}/LICENSE

%files
%license %{_licensedir}/%{name}/LICENSE
%{_bindir}/prowl

%changelog
* Thu Dec 04 2026 Ryoku <releases@ryoku.dev> - 0.17.3-1
- Initial repackaging of the upstream prowl release binary for Ryoku Oni.
