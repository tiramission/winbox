package winapi

import (
	"image"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	winRT                  = windows.NewLazySystemDLL("combase.dll")
	roInitialize           = winRT.NewProc("RoInitialize")
	roUninitialize         = winRT.NewProc("RoUninitialize")
	roGetActivationFactory = winRT.NewProc("RoGetActivationFactory")
	windowsCreateString    = winRT.NewProc("WindowsCreateString")
	windowsDeleteString    = winRT.NewProc("WindowsDeleteString")
	d3d11                  = windows.NewLazySystemDLL("d3d11.dll")
	createD3DDevice        = d3d11.NewProc("D3D11CreateDevice")
	createDirect3DDevice   = d3d11.NewProc("CreateDirect3D11DeviceFromDXGIDevice")
)

var (
	captureItemInteropID = captureGUID("{3628e81b-3cac-4c60-b7f4-23ce0e0c3356}")
	captureItemID        = captureGUID("{79c3f95b-31f7-4ec2-a464-632ef5d30760}")
	framePoolFactoryID   = captureGUID("{589b103f-6bbc-5df5-a991-02e28b3b66d5}")
	dxgiDeviceID         = captureGUID("{54ec77fa-1377-44e6-8c32-88fd5f44c84c}")
	dxgiAccessID         = captureGUID("{a9b3d012-3df2-4ee3-b8d1-8695f457d3c1}")
	texture2DID          = captureGUID("{6f15aaf2-d208-4e89-9ab4-489535d34f9c}")
	closableID           = captureGUID("{30d5a829-7fa4-4026-83bb-d75bae4ea99e}")
	sessionCursorID      = captureGUID("{2c39ae40-7d2e-5044-804e-8b6799d4cf9e}")
)

func captureGUID(value string) windows.GUID {
	id, err := windows.GUIDFromString(value)
	if err != nil {
		panic(err)
	}
	return id
}

func captureFactory(class string, id *windows.GUID) unsafe.Pointer {
	name, err := windows.UTF16FromString(class)
	if err != nil {
		return nil
	}
	var handle uintptr
	hr, _, _ := windowsCreateString.Call(uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)-1), uintptr(unsafe.Pointer(&handle)))
	if int32(hr) < 0 {
		return nil
	}
	defer windowsDeleteString.Call(handle)
	var object unsafe.Pointer
	hr, _, _ = roGetActivationFactory.Call(handle, uintptr(unsafe.Pointer(id)), uintptr(unsafe.Pointer(&object)))
	if int32(hr) < 0 {
		return nil
	}
	return object
}

func captureInterface(object unsafe.Pointer, id *windows.GUID) unsafe.Pointer {
	var result unsafe.Pointer
	if hr := comMethod(object, 0, uintptr(unsafe.Pointer(id)), uintptr(unsafe.Pointer(&result))); int32(hr) < 0 {
		return nil
	}
	return result
}

func closeCaptureObject(object unsafe.Pointer) {
	if closable := captureInterface(object, &closableID); closable != nil {
		comMethod(closable, 6)
		comMethod(closable, 2)
	}
	comMethod(object, 2)
}

type graphicsSize struct{ Width, Height int32 }

func grabGraphicsWindow(hwnd uintptr, outer, visible image.Rectangle) *image.RGBA {
	if roInitialize.Find() != nil || createD3DDevice.Find() != nil || createDirect3DDevice.Find() != nil {
		return nil
	}
	hr, _, _ := roInitialize.Call(1)
	if int32(hr) < 0 {
		return nil
	}
	defer roUninitialize.Call()
	interop := captureFactory("Windows.Graphics.Capture.GraphicsCaptureItem", &captureItemInteropID)
	if interop == nil {
		return nil
	}
	defer comMethod(interop, 2)
	var item unsafe.Pointer
	if hr := comMethod(interop, 3, hwnd, uintptr(unsafe.Pointer(&captureItemID)), uintptr(unsafe.Pointer(&item))); int32(hr) < 0 || item == nil {
		return nil
	}
	defer comMethod(item, 2)
	var size graphicsSize
	if hr := comMethod(item, 7, uintptr(unsafe.Pointer(&size))); int32(hr) < 0 || size.Width <= 0 || size.Height <= 0 {
		return nil
	}
	var device, context unsafe.Pointer
	const hardware, bgraSupport, sdkVersion = 1, 0x20, 7
	hr, _, _ = createD3DDevice.Call(0, hardware, 0, bgraSupport, 0, 0, sdkVersion, uintptr(unsafe.Pointer(&device)), 0, uintptr(unsafe.Pointer(&context)))
	if int32(hr) < 0 || device == nil || context == nil {
		return nil
	}
	defer comMethod(device, 2)
	defer comMethod(context, 2)
	dxgi := captureInterface(device, &dxgiDeviceID)
	if dxgi == nil {
		return nil
	}
	defer comMethod(dxgi, 2)
	var graphicsDevice unsafe.Pointer
	hr, _, _ = createDirect3DDevice.Call(uintptr(dxgi), uintptr(unsafe.Pointer(&graphicsDevice)))
	if int32(hr) < 0 || graphicsDevice == nil {
		return nil
	}
	defer comMethod(graphicsDevice, 2)
	factory := captureFactory("Windows.Graphics.Capture.Direct3D11CaptureFramePool", &framePoolFactoryID)
	if factory == nil {
		return nil
	}
	defer comMethod(factory, 2)
	var pool unsafe.Pointer
	const bgra8 = 87
	packedSize := uintptr(uint32(size.Width)) | uintptr(uint32(size.Height))<<32
	if hr := comMethod(factory, 6, uintptr(graphicsDevice), bgra8, 2, packedSize, uintptr(unsafe.Pointer(&pool))); int32(hr) < 0 || pool == nil {
		return nil
	}
	defer closeCaptureObject(pool)
	var session unsafe.Pointer
	if hr := comMethod(pool, 10, uintptr(item), uintptr(unsafe.Pointer(&session))); int32(hr) < 0 || session == nil {
		return nil
	}
	defer closeCaptureObject(session)
	if cursor := captureInterface(session, &sessionCursorID); cursor != nil {
		comMethod(cursor, 7, 0)
		comMethod(cursor, 2)
	}
	if hr := comMethod(session, 6); int32(hr) < 0 {
		return nil
	}
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		var frame unsafe.Pointer
		if hr := comMethod(pool, 7, uintptr(unsafe.Pointer(&frame))); int32(hr) < 0 {
			return nil
		}
		if frame != nil {
			defer closeCaptureObject(frame)
			return readGraphicsFrame(frame, device, context, outer, visible)
		}
		time.Sleep(8 * time.Millisecond)
	}
	return nil
}

type captureTextureDesc struct {
	width, height, levels, arraySize, format, samples, quality, usage, bind, cpu, misc uint32
}

func readGraphicsFrame(frame, device, context unsafe.Pointer, outer, visible image.Rectangle) *image.RGBA {
	var size graphicsSize
	if hr := comMethod(frame, 8, uintptr(unsafe.Pointer(&size))); int32(hr) < 0 {
		return nil
	}
	bounds := visible
	dimensions := image.Pt(int(size.Width), int(size.Height))
	if dimensions == outer.Size() {
		bounds = outer
	} else if dimensions != visible.Size() {
		return nil
	}
	var surface unsafe.Pointer
	if hr := comMethod(frame, 6, uintptr(unsafe.Pointer(&surface))); int32(hr) < 0 || surface == nil {
		return nil
	}
	defer comMethod(surface, 2)
	access := captureInterface(surface, &dxgiAccessID)
	if access == nil {
		return nil
	}
	defer comMethod(access, 2)
	var texture unsafe.Pointer
	if hr := comMethod(access, 3, uintptr(unsafe.Pointer(&texture2DID)), uintptr(unsafe.Pointer(&texture))); int32(hr) < 0 || texture == nil {
		return nil
	}
	defer comMethod(texture, 2)
	var desc captureTextureDesc
	comMethod(texture, 10, uintptr(unsafe.Pointer(&desc)))
	if desc.width < uint32(size.Width) || desc.height < uint32(size.Height) {
		return nil
	}
	desc.usage, desc.bind, desc.cpu, desc.misc = 3, 0, 0x20000, 0
	var staging unsafe.Pointer
	if hr := comMethod(device, 5, uintptr(unsafe.Pointer(&desc)), 0, uintptr(unsafe.Pointer(&staging))); int32(hr) < 0 || staging == nil {
		return nil
	}
	defer comMethod(staging, 2)
	comMethod(context, 47, uintptr(staging), uintptr(texture))
	var mapped struct {
		pixels        *byte
		stride, depth uint32
	}
	if hr := comMethod(context, 14, uintptr(staging), 0, 1, 0, uintptr(unsafe.Pointer(&mapped))); int32(hr) < 0 {
		return nil
	}
	defer comMethod(context, 15, uintptr(staging), 0)
	if mapped.pixels == nil || mapped.stride < uint32(size.Width)*4 {
		return nil
	}
	pixels := image.NewRGBA(bounds)
	raw := unsafe.Slice(mapped.pixels, int(mapped.stride)*int(size.Height))
	visibleAlpha := false
	for row := 0; row < int(size.Height); row++ {
		for column := 0; column < int(size.Width)*4; column += 4 {
			source, target := row*int(mapped.stride)+column, row*pixels.Stride+column
			alpha := raw[source+3]
			pixels.Pix[target], pixels.Pix[target+1], pixels.Pix[target+2], pixels.Pix[target+3] =
				min(alpha, raw[source+2]), min(alpha, raw[source+1]), min(alpha, raw[source]), alpha
			visibleAlpha = visibleAlpha || alpha != 0
		}
	}
	if !visibleAlpha {
		return nil
	}
	return pixels.SubImage(visible).(*image.RGBA)
}
