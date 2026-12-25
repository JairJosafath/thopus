/*
Copyright 2026 The thopus Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package git

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/format/packfile"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/protocol/packp"
	"github.com/go-git/go-git/v5/plumbing/protocol/packp/capability"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/plumbing/transport/client"
	"github.com/go-git/go-git/v5/storage/memory"

	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// errNoPartialFetch is a host that sends no part of a repository.
var errNoPartialFetch = errors.New("the host sends no part of a repository")

// partial fetches parts of one repository into memory.
type partial struct {
	endpoint *transport.Endpoint
	auth     transport.AuthMethod
	store    *memory.Storage
}

// fetchFolder reads dir of the repository at commit without the rest of it: a
// template in a big repository, thopus's own among them, would else bring all
// of that, with its history, into the operator's memory (#816). refs are the
// repository's. As with a clone, one of its branches or tags has to reach the
// commit: a host may hand out a commit of somebody's fork under this address
// too. The error is errNoPartialFetch, or one of the host's, when only a
// clone can tell.
func fetchFolder(ctx context.Context, repoURL string, refs []*plumbing.Reference, commit plumbing.Hash, dir string,
	creds *ports.Credentials) (scaffold.Tree, error) {
	endpoint, err := transport.NewEndpoint(repoURL)
	if err != nil {
		return nil, err
	}
	p := partial{endpoint: endpoint, store: memory.NewStorage()}
	if a := auth(creds); a != nil {
		p.auth = a
	}
	var tips []plumbing.Hash
	for _, r := range refs {
		if r.Type() == plumbing.HashReference && (r.Name().IsBranch() || r.Name().IsTag()) {
			tips = append(tips, r.Hash())
		}
	}
	// The commits alone, without a file or a folder.
	if err := p.fetch(ctx, tips, packp.FilterTreeDepth(0), 0); err != nil {
		return nil, err
	}
	c, err := object.GetCommit(p.store, commit)
	if err != nil {
		return nil, fmt.Errorf("%w: commit %s not found in %s", ports.ErrUnpinnedRef, commit, repoURL)
	}
	// Its folders, without the files.
	if err := p.fetch(ctx, []plumbing.Hash{commit}, packp.FilterBlobNone(), 1); err != nil {
		return nil, err
	}
	root, err := object.GetTree(p.store, c.TreeHash)
	if err != nil {
		return nil, err
	}
	if dir != "" {
		if root, err = root.Tree(dir); errors.Is(err, object.ErrDirectoryNotFound) {
			return nil, fmt.Errorf("%w: %s has no directory %s at %s", ports.ErrTemplatePathNotFound, repoURL, dir, commit)
		} else if err != nil {
			return nil, err
		}
	}
	return p.files(ctx, root)
}

// files fetches and reads the regular files below root, as readTree does.
func (p partial) files(ctx context.Context, root *object.Tree) (scaffold.Tree, error) {
	entries := map[string]object.TreeEntry{}
	var blobs []plumbing.Hash
	seen := map[plumbing.Hash]bool{}
	walker := object.NewTreeWalker(root, true, nil)
	defer walker.Close()
	for {
		name, entry, err := walker.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if entry.Mode != filemode.Regular && entry.Mode != filemode.Executable && entry.Mode != filemode.Deprecated {
			continue
		}
		entries[name] = entry
		if !seen[entry.Hash] {
			seen[entry.Hash] = true
			blobs = append(blobs, entry.Hash)
		}
	}
	if len(blobs) > 0 {
		if err := p.fetch(ctx, blobs, "", 0); err != nil {
			return nil, err
		}
	}
	tree := scaffold.Tree{}
	for name, entry := range entries {
		blob, err := object.GetBlob(p.store, entry.Hash)
		if err != nil {
			return nil, err
		}
		r, err := blob.Reader()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(r)
		_ = r.Close()
		if err != nil {
			return nil, err
		}
		tree[name] = scaffold.File{Data: data, Executable: entry.Mode == filemode.Executable}
	}
	return tree, nil
}

// fetch brings wants, without what filter leaves out, into the store; depth 0
// is all of the history.
func (p partial) fetch(ctx context.Context, wants []plumbing.Hash, filter packp.Filter, depth int) (err error) {
	c, err := client.NewClient(p.endpoint)
	if err != nil {
		return err
	}
	session, err := c.NewUploadPackSession(p.endpoint, p.auth)
	if err != nil {
		return err
	}
	defer func() { _ = session.Close() }()
	has, err := session.AdvertisedReferencesContext(ctx)
	if err != nil {
		return err
	}
	// Both of the first two together say that any object may be asked for, a
	// file's too.
	for _, needed := range []capability.Capability{capability.AllowTipSHA1InWant, capability.AllowReachableSHA1InWant,
		capability.Filter, capability.Shallow} {
		if !has.Capabilities.Supports(needed) {
			return errNoPartialFetch
		}
	}
	req := packp.NewUploadPackRequest()
	req.Wants, req.Filter, req.Depth = wants, filter, packp.DepthCommits(depth)
	for _, use := range []capability.Capability{capability.OFSDelta, capability.Filter, capability.Shallow} {
		if err := req.Capabilities.Set(use); err != nil {
			return err
		}
	}
	pack, err := session.UploadPack(ctx, req)
	if err != nil {
		return err
	}
	defer func() { _ = pack.Close() }()
	return packfile.UpdateObjectStorage(p.store, pack)
}
