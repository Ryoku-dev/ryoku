Name:           piper-voice-en-us-ljspeech
Version:        1.0.0
Release:        1%{?dist}
Summary:        Piper LJ Speech voice, the default Ryoku Oni Helper reading voice
License:        MIT
URL:            https://huggingface.co/rhasspy/piper-voices
%global voice en_US-ljspeech-medium
%global base %{url}/resolve/v%{version}/en/en_US/ljspeech/medium
Source0:        %{base}/%{voice}.onnx#/%{voice}-%{version}.onnx
Source1:        %{base}/%{voice}.onnx.json#/%{voice}-%{version}.onnx.json
Source2:        %{base}/MODEL_CARD#/%{voice}-%{version}.MODEL_CARD
BuildArch:      noarch

%description
Piper's LJ Speech voice at medium quality: a US English female voice trained
on the public domain LJ Speech recordings. Ryoku Oni Helper reads aloud with
it by default and finds it in %{_datadir}/piper-voices.

%prep
%setup -q -c -T
cp -p %{SOURCE2} MODEL_CARD

%build

%install
install -Dpm0644 %{SOURCE0} %{buildroot}%{_datadir}/piper-voices/%{voice}.onnx
install -Dpm0644 %{SOURCE1} %{buildroot}%{_datadir}/piper-voices/%{voice}.onnx.json

%files
%license MODEL_CARD
%{_datadir}/piper-voices/%{voice}.onnx
%{_datadir}/piper-voices/%{voice}.onnx.json

%changelog
* Mon Dec 07 2026 Ryoku <releases@ryoku.dev> - 1.0.0-1
- The default English voice for Ryoku Oni Helper read aloud.
