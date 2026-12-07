Name:           codex-acp-bin
Version:        2.13.0
Release:        1%{?dist}
Summary:        Agent Client Protocol adapter for Codex that Ryoku Oni runs
# Apache-2.0 for the adapter; its bundle also carries MIT, ISC and BSD-3-Clause
# libraries (zod, diff, cross-spawn, which and others).
License:        Apache-2.0 AND MIT AND ISC AND BSD-3-Clause
URL:            https://github.com/agentclientprotocol/codex-acp
Source0:        https://registry.npmjs.org/@agentclientprotocol/codex-acp/-/codex-acp-%{version}.tgz#/codex-acp-%{version}.tgz
BuildArch:      noarch
BuildRequires:  tar
BuildRequires:  gzip
Provides:       codex-acp = %{version}
Conflicts:      codex-acp
Requires:       nodejs24

%description
codex-acp lets an Agent Client Protocol client such as Ryoku Oni chat with Codex.
This package repackages the upstream npm release, whose dist/index.js is one
bundled file, so it needs Node.js and nothing else. The adapter runs the Codex
CLI the person already has, named by CODEX_PATH, which Oni sets when it starts
the adapter; the Codex CLI that npm would bundle is not installed.

%prep
%setup -q -c -T
%{__tar} -xzf %{SOURCE0}

%build

%install
install -Dpm0644 package/dist/index.js %{buildroot}%{_prefix}/lib/codex-acp/index.js
install -Dpm0644 package/package.json %{buildroot}%{_prefix}/lib/codex-acp/package.json
install -d %{buildroot}%{_bindir}
cat > %{buildroot}%{_bindir}/codex-acp <<'WRAPPER'
#!/bin/sh
exec node /usr/lib/codex-acp/index.js "$@"
WRAPPER
chmod 0755 %{buildroot}%{_bindir}/codex-acp

%files
%license package/LICENSE
%{_bindir}/codex-acp
%{_prefix}/lib/codex-acp/

%changelog
* Mon Dec 07 2026 Ryoku <releases@ryoku.dev> - 2.13.0-1
- Initial repackaging of the upstream codex-acp npm release for Ryoku Oni.
