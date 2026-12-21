module github.com/kovidgoyal/imaging

go 1.26.0

require (
	github.com/gen2brain/jxl v0.2.3
	github.com/google/go-cmp v0.7.0
	github.com/kovidgoyal/go-parallel v1.1.1
	github.com/kovidgoyal/go-shm v1.0.0
	github.com/rwcarlsen/goexif v0.0.0-20190401172101-9e8deecbddbd
	github.com/stretchr/testify v1.12.1
	golang.org/x/image v0.49.0
	golang.org/x/sys v0.51.0
)

require go.yaml.in/yaml/v3 v3.0.5 // indirect

replace github.com/gen2brain/jxl => github.com/kovidgoyal/jxl v0.0.0-20261221080528-72858b950816
