#!/usr/bin/env python3
"""Build-time only: verify private dependency, add the owned data-only hero seam."""
import json
from pathlib import Path
from policy import sha, require
from worker import renderer_manifest

root=Path('/opt/ryoku-inspector/renderer')
manifest=renderer_manifest(root)
original=sha((root/'manifest.json').read_bytes())
for source,name in (('ProfileStore.qml','qml/Ryoku/Ui/Singletons/ProfileStore.qml'),('Quickshell.qml','qml/Quickshell/Quickshell.qml'),('Ambient.qml','hub/Singletons/Ambient.qml'),('CardMedia.qml','hub/Singletons/CardMedia.qml')):
    overlay=(Path('/opt/ryoku-inspector')/source).read_bytes()
    (root/name).write_bytes(overlay)
    manifest['files'][name]=sha(overlay)
qmldir=root/'hub/Singletons/qmldir'
names=qmldir.read_bytes().rstrip()+b'\n'
require(b'CardMedia' not in names,'bundle already has CardMedia')
qmldir.write_bytes(names+b'singleton CardMedia 1.0 CardMedia.qml\n')
manifest['files']['hub/Singletons/qmldir']=sha(qmldir.read_bytes())
manifest['baseManifestSha']=original
manifest['version']+='-inspector-hero3'
(root/'manifest.json').write_text(json.dumps(manifest,sort_keys=True,indent=2)+'\n')
