package aria2rpc

type Download struct {
	GID           string `json:"gid"`
	Status        string `json:"status"`
	InfoHash      string `json:"infoHash"`
	NumSeeders    string `json:"numSeeders"`
	Connections   string `json:"connections"`
	DownloadSpeed string `json:"downloadSpeed"`
	UploadSpeed   string `json:"uploadSpeed"`
}

type Peer struct {
	PeerID        string `json:"peerId"`
	IP            string `json:"ip"`
	Port          string `json:"port"`
	Bitfield      string `json:"bitfield"`
	AmChoking     string `json:"amChoking"`
	PeerChoking   string `json:"peerChoking"`
	DownloadSpeed string `json:"downloadSpeed"`
	UploadSpeed   string `json:"uploadSpeed"`
	Seeder        string `json:"seeder"`
		Status        string `json:"status"`
}
