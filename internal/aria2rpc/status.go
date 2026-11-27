package aria2rpc

import (
	"context"
	"errors"
	"strings"
)

type DownloadStatus struct {
	GID             string `json:"gid"`
	Status          string `json:"status"`
	InfoHash        string `json:"infoHash"`
	CompletedLength string `json:"completedLength"`
	TotalLength     string `json:"totalLength"`
	DownloadSpeed   string `json:"downloadSpeed"`
	UploadSpeed     string `json:"uploadSpeed"`
	Connections     string `json:"connections"`
	NumSeeders     string `json:"numSeeders"`
	Bitfield        string `json:"bitfield"`
}

func (c *Client) TellStatus(ctx context.Context, gid string) (DownloadStatus, error) {
	if strings.TrimSpace(gid) == "" {
		return DownloadStatus{}, errors.New("GID must not be empty")
	}
	var result DownloadStatus
	err := c.call(ctx, "aria2.tellStatus", []interface{}{gid, []string{}}, &result)
	return result, err
}
