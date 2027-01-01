package model

// Upload is a new version of a project, received but not applied.
type Upload struct {
	ID      string     `json:"id"`
	Same    int        `json:"same"`
	Added   UploadList `json:"added"`
	Changed UploadList `json:"changed"`
	Removed UploadList `json:"removed"`
	Kept    UploadList `json:"kept"`   // the ones of the server win
	Edited  UploadList `json:"edited"` // changed by hand since the previous upload
}

// UploadList has the number of files and the first names.
type UploadList struct {
	Total int      `json:"total"`
	Files []string `json:"files"`
}

// UploadedVersion is an applied one that can still be taken back.
type UploadedVersion struct {
	ID   string `json:"id"`
	At   string `json:"at"`
	Name string `json:"name"`
}
