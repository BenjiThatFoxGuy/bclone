// Package api contains definitions for e621's (and compatible e621ng
// instances') JSON API — see https://e621.net/wiki_pages/2425 for the
// upstream documentation this is modelled on.
package api

import "encoding/json"

// Post is a single post as returned by GET /posts.json.
type Post struct {
	ID        int64  `json:"id"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
	File      File   `json:"file"`
	Rating    string `json:"rating"`
}

// UnmarshalJSON accepts both the legacy file object and e621's v2 files
// object, normalizing the latter into File for the rest of the backend.
func (p *Post) UnmarshalJSON(data []byte) error {
	type postAlias Post
	var decoded struct {
		postAlias
		Files struct {
			Meta struct {
				Ext  string `json:"ext"`
				Size int64  `json:"size"`
				MD5  string `json:"md5"`
			} `json:"meta"`
			Original struct {
				Width  int    `json:"width"`
				Height int    `json:"height"`
				URL    string `json:"url"`
			} `json:"original"`
		} `json:"files"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*p = Post(decoded.postAlias)
	if p.File == (File{}) {
		p.File = File{
			Width:  decoded.Files.Original.Width,
			Height: decoded.Files.Original.Height,
			Ext:    decoded.Files.Meta.Ext,
			Size:   decoded.Files.Meta.Size,
			MD5:    decoded.Files.Meta.MD5,
			URL:    decoded.Files.Original.URL,
		}
	}
	return nil
}

// File describes the actual media backing a Post. URL is omitted by the
// API (left as "") when the post's file isn't visible to the requesting
// user, e.g. a deleted post without the right permissions to view it.
type File struct {
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Ext    string `json:"ext"`
	Size   int64  `json:"size"`
	MD5    string `json:"md5"`
	URL    string `json:"url"`
}

// PostsResponse is the top-level response from GET /posts.json.
type PostsResponse struct {
	Posts []Post `json:"posts"`
}

// UnmarshalJSON accepts both e621's v2 bare-array response and the legacy
// {"posts": [...]} wrapper.
func (r *PostsResponse) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '[' {
		return json.Unmarshal(data, &r.Posts)
	}
	type responseAlias PostsResponse
	var decoded responseAlias
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*r = PostsResponse(decoded)
	return nil
}
