package tidy

const (
	archive  = "Archives"
	document = "Documents"
	music    = "Music"
	picture  = "Pictures"
	program  = "Programs"
	video    = "Videos"
)

var categories = map[string]string{
	// Pictures
	".png":  picture,
	".jpg":  picture,
	".jpeg": picture,
	".gif":  picture,
	".bmp":  picture,
	".webp": picture,
	".svg":  picture,
	".tif":  picture,
	".tiff": picture,
	".ico":  picture,
	".heic": picture,
	".heif": picture,
	".avif": picture,
	".psd":  picture,
	".dng":  picture,
	".cr2":  picture,
	".nef":  picture,
	".arw":  picture,

	// Documents
	".pdf":  document,
	".doc":  document,
	".docx": document,
	".odt":  document,
	".rtf":  document,
	".txt":  document,
	".md":   document,
	".tex":  document,
	".xls":  document,
	".xlsx": document,
	".ods":  document,
	".csv":  document,
	".ppt":  document,
	".pptx": document,
	".odp":  document,
	".epub": document,
	".mobi": document,

	// Music
	".mp3":  music,
	".flac": music,
	".wav":  music,
	".aac":  music,
	".ogg":  music,
	".opus": music,
	".m4a":  music,
	".wma":  music,
	".aiff": music,
	".mid":  music,

	// Videos
	".mp4":  video,
	".mkv":  video,
	".avi":  video,
	".mov":  video,
	".wmv":  video,
	".flv":  video,
	".webm": video,
	".m4v":  video,
	".mpg":  video,
	".mpeg": video,
	".3gp":  video,

	// Programs
	".exe":  program,
	".msi":  program,
	".msix": program,
	".appx": program,
	".apk":  program,
	".dmg":  program,
	".deb":  program,
	".rpm":  program,

	// Archives
	".zip": archive,
	".7z":  archive,
	".rar": archive,
	".tar": archive,
	".gz":  archive,
	".tgz": archive,
	".bz2": archive,
	".xz":  archive,
	".cab": archive,
	".iso": archive,
}

var ignoreList = map[string]struct{}{
	"":            {}, // ignores files with no extensions
	".tmp":        {},
	".temp":       {},
	".part":       {},
	".partial":    {},
	".crdownload": {},
	".opdownload": {},
	".download":   {},
	".!ut":        {},
}
