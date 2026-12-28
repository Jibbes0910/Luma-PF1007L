# Sources and acknowledgments

The MIT license in this repository covers the original Luma code. Separate dependencies and device firmware retain their own terms.

- Board support comes from [Paolo Rosson’s PF1007L project](https://github.com/pangoleen/ormarch-picture-frame/tree/4207b5c2f6d6615bf6a18fb725cc7a77dd532065). Its experiments informed the light sensor, accelerometer and panel support. Its build fetches [U-Boot](https://github.com/u-boot/u-boot/tree/e50b1e8715011def8aff1588081a2649a2c6cd47) and applies the PF1007L work by Wes Bos and subsequent board changes. The wizard reuses the upstream extractor, device tree, kernel patch and build scripts from that pinned revision.
- The build uses [Linux](https://www.kernel.org/) 7.2.10, [Radxa AIC8800](https://github.com/radxa-pkg/aic8800/tree/e9e43ed79c50483080e9bcdfb08caeeb869d7191) sources and radio firmware, and [Alpine Linux](https://www.alpinelinux.org/) packages including BusyBox, musl, WPA Supplicant, Dropbear, time zone data, regulatory data, and CA certificates. Inspect build/userspace.sh for details. Package revisions may change.
- Go dependencies include [x/image](https://pkg.go.dev/golang.org/x/image), [x/text](https://pkg.go.dev/golang.org/x/text), [x/sys](https://pkg.go.dev/golang.org/x/sys) and [go-qrcode](https://github.com/skip2/go-qrcode). Module versions and checksums are recorded under src and fallback.
- Optional forecast data comes from [Open-Meteo](https://open-meteo.com/). Check its [terms](https://open-meteo.com/en/terms) for your application.

The repository distributes source and synthetic screenshots. A locally generated image also contains software under other licenses, proprietary firmware from the owner’s device, and potentially credentials. Keep that image private. Anyone considering binary redistribution needs to assess the applicable license, source distribution and firmware requirements separately.

## Upstream board project notice

MIT License

Copyright (c) 2026 Paolo Rosson

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
