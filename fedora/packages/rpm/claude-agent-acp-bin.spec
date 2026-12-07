Name:           claude-agent-acp-bin
Version:        0.115.0
Release:        1%{?dist}
Summary:        Agent Client Protocol adapter for Claude Code that Ryoku Oni runs
License:        Apache-2.0
URL:            https://github.com/agentclientprotocol/claude-agent-acp
Source0:        %{url}/releases/download/v%{version}/claude-agent-acp-linux-x64.tar.gz#/claude-agent-acp-%{version}-x86_64.tar.gz
Source1:        %{url}/raw/v%{version}/LICENSE#/claude-agent-acp-LICENSE
BuildRequires:  tar
BuildRequires:  gzip
Provides:       claude-agent-acp = %{version}
Conflicts:      claude-agent-acp
Requires:       glibc
ExclusiveArch:  x86_64
AutoReqProv:    no
%global debug_package %{nil}
# The adapter is a compiled JavaScript runtime whose program text follows the
# ELF image; stripping or rewriting the file would destroy it.
%global __os_install_post %{nil}

%description
claude-agent-acp lets an Agent Client Protocol client such as Ryoku Oni chat with
Claude Code. This package repackages the upstream standalone release and keeps
only the adapter; the archive's second copy of the Claude CLI is left out. The
adapter runs the Claude Code CLI the person already has, named by
CLAUDE_CODE_EXECUTABLE, which Oni sets when it starts the adapter.

%prep
%setup -q -c -T
%{__tar} -xzf %{SOURCE0} claude-agent-acp
cp -p %{SOURCE1} LICENSE

%build

%install
install -Dpm0755 claude-agent-acp %{buildroot}%{_bindir}/claude-agent-acp

%files
%license LICENSE
%{_bindir}/claude-agent-acp

%changelog
* Mon Dec 07 2026 Ryoku <releases@ryoku.dev> - 0.115.0-1
- Initial repackaging of the upstream claude-agent-acp release for Ryoku Oni.
