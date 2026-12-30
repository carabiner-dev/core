// SPDX-FileCopyrightText: Copyright 2026 Carabiner Systems, Inc
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"errors"
	"testing"
)

func folderAnchor(path string) *TargetAnchor {
	return &TargetAnchor{At: &TargetAnchor_FolderPath{FolderPath: path}}
}

func repositoryAnchor(id string) *TargetAnchor {
	return &TargetAnchor{At: &TargetAnchor_RepositoryId{RepositoryId: id}}
}

func codebaseAnchor(id string) *TargetAnchor {
	return &TargetAnchor{At: &TargetAnchor_CodebaseId{CodebaseId: id}}
}

func artifactAnchor(id string) *TargetAnchor {
	return &TargetAnchor{At: &TargetAnchor_ArtifactId{ArtifactId: id}}
}

func TestTargetAnchorValidate(t *testing.T) {
	for _, bad := range []*TargetAnchor{nil, {}, folderAnchor("build"), repositoryAnchor(""), codebaseAnchor(""), artifactAnchor(""), {At: &TargetAnchor_Project{}}} {
		if err := bad.Validate(); !errors.Is(err, ErrInvalidTargetAnchor) {
			t.Errorf("Validate(%v) = %v, want ErrInvalidTargetAnchor", bad, err)
		}
	}
	for _, good := range []*TargetAnchor{{At: &TargetAnchor_Project{Project: true}}, folderAnchor("/"), folderAnchor("/libs/go"), repositoryAnchor("r-main"), codebaseAnchor("cb-web"), artifactAnchor("art-image")} {
		if err := good.Validate(); err != nil {
			t.Errorf("Validate(%s) = %v", good.Key(), err)
		}
	}
	if k := folderAnchor("/libs").Key(); k != "folder:/libs" {
		t.Errorf("Key = %q", k)
	}
	if k := artifactAnchor("art-image").Key(); k != "artifact:art-image" {
		t.Errorf("Key = %q", k)
	}
}
