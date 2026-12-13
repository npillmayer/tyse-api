module github.com/npillmayer/tyse-api

go 1.27.4

require (
	github.com/npillmayer/cords v0.1.2-alpha.3
	github.com/npillmayer/css-box-layout v0.0.0
	github.com/npillmayer/khipu v0.0.0
	github.com/npillmayer/pagelayout v0.0.0
	github.com/npillmayer/typography v0.0.0
	github.com/npillmayer/w3c-dom v0.0.0
)

require (
	github.com/andybalholm/cascadia v1.3.3 // indirect
	github.com/davecgh/go-spew v1.1.1 // indirect
	github.com/gorilla/css v1.0.0 // indirect
	github.com/jolestar/go-commons-pool v2.0.0+incompatible // indirect
	github.com/npillmayer/arithm v0.0.0 // indirect
	github.com/npillmayer/opentype v0.0.0 // indirect
	github.com/npillmayer/schuko v0.2.0-alpha.3.0.20261128202021-1177733594de // indirect
	github.com/npillmayer/tree v0.0.0-20260127205735-9aa4bb66c981 // indirect
	github.com/npillmayer/uax v0.3.0-alpha1.0.20261208153712-7a046efcdcb2 // indirect
	github.com/rivo/uniseg v0.4.7 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/image v0.34.0 // indirect
	golang.org/x/net v0.49.0 // indirect
	golang.org/x/text v0.33.0 // indirect
)

// Sibling checkouts supply the engines and their local dependencies.
replace (
	github.com/npillmayer/arithm => ../arithm
	github.com/npillmayer/cords => ../cords
	github.com/npillmayer/css-box-layout => ../css-box-layout
	github.com/npillmayer/khipu => ../khipu
	github.com/npillmayer/opentype => ../opentype
	github.com/npillmayer/pagelayout => ../pagelayout
	github.com/npillmayer/schuko => ../schuko
	github.com/npillmayer/tree => ../tree
	github.com/npillmayer/typography => ../typography
	github.com/npillmayer/uax => ../uax
	github.com/npillmayer/w3c-dom => ../w3c-dom
)
