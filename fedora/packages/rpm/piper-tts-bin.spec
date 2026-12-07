Name:           piper-tts-bin
Version:        2023.11.14.2
Release:        1%{?dist}
Summary:        Fast local text to speech that Ryoku Oni Helper reads aloud with
License:        MIT
URL:            https://github.com/rhasspy/piper
%global upstream_tag 2023.11.14-2
Source0:        %{url}/releases/download/%{upstream_tag}/piper_linux_x86_64.tar.gz#/piper-%{version}-x86_64.tar.gz
Source1:        https://raw.githubusercontent.com/rhasspy/piper/%{upstream_tag}/LICENSE.md#/piper-LICENSE
BuildRequires:  tar
BuildRequires:  gzip
Provides:       piper-tts = %{version}
Conflicts:      piper-tts
Requires:       glibc
Requires:       libgcc
Requires:       libstdc++
ExclusiveArch:  x86_64
AutoReqProv:    no
%global debug_package %{nil}
# Prebuilt upstream: leave the program and its bundled libraries as released;
# they find each other through RUNPATH $ORIGIN, which the rpath check flags.
%global __os_install_post %{nil}
%global __arch_install_post %{nil}

%description
Piper is a fast local text to speech engine. Ryoku Oni Helper starts it for
one sentence at a time while it reads aloud, and never otherwise. This package
repackages the last upstream prebuilt release of the C++ program with its
private onnxruntime, espeak-ng and piper-phonemize libraries and espeak-ng data
into %{_prefix}/lib/piper-tts, and reaches it as piper-tts.

%prep
%setup -q -c -T
%{__tar} -xzf %{SOURCE0}
cp -p %{SOURCE1} LICENSE

%build

%install
install -dm0755 %{buildroot}%{_prefix}/lib/piper-tts
cp -a piper/. %{buildroot}%{_prefix}/lib/piper-tts/
rm -rf %{buildroot}%{_prefix}/lib/piper-tts/pkgconfig
install -dm0755 %{buildroot}%{_bindir}
ln -s ../lib/piper-tts/piper %{buildroot}%{_bindir}/piper-tts

%files
%license LICENSE
%{_prefix}/lib/piper-tts
%{_bindir}/piper-tts

%changelog
* Mon Dec 07 2026 Ryoku <releases@ryoku.dev> - 2023.11.14.2-1
- Initial repackaging of the upstream Piper release for Ryoku Oni Helper.
