# github.com/gogpu/wgpu hal/vulkan/vk

Vulkan bindings generated from vk.xml, which open libvulkan at run time.

- **Upstream:** the `hal/vulkan/vk` package of github.com/gogpu/wgpu at 3e9824c, non-test
  sources
- **Licence:** MIT (`LICENSE`)
- **Used by:** `gpu`

## Pin the loader

`LYS_LIBVULKAN` names the loader to open. A build can pin the default, `libvulkan.so.1`:

```sh
go build -ldflags '-X github.com/stubbedev/lys/lib/third_party/vk.defaultLibrary=/path/to/libvulkan.so.1'
```

## Differences from upstream

Library calls:

- Calls go through purego, not goffi (`internal/ffi`), since one program can link only one
  of their runtime shims. A float argument panics.
- Arguments stay reachable until the call returns.
- `vkGetDeviceProcAddr` is looked up per instance.
- `LYS_LIBVULKAN` and `defaultLibrary` choose the loader.

Fixed types and constants:

- C `int` is `int32` ([pull request](https://github.com/gogpu/wgpu/pull/372)).
- Thirteen `VkFlags64` types are 64 bits wide, and four `VkFlags` types 32.
- `VideoDecodeH264PictureLayoutFlagBitsKHR` is 32 bits wide.
- `StructureTypeCalibratedTimestampInfoKhr` has the header's value.
- `VkVideoDecodeVP9PictureInfoKHR::referenceNameSlotIndices` is an array of 3.

Commands that load (they had wrappers but stayed nil):

- Dmabuf export and import: `vkGetMemoryFdKHR`, `vkGetMemoryFdPropertiesKHR`,
  `vkGetImageDrmFormatModifierPropertiesEXT`, `vkGetPhysicalDeviceFormatProperties2`
  ([pull request](https://github.com/gogpu/wgpu/pull/373)),
  `vkGetPhysicalDeviceImageFormatProperties2`, `vkBindImageMemory2` and
  `vkGetImageMemoryRequirements2`.
- Instances without surface extensions
  ([pull request](https://github.com/gogpu/wgpu/pull/374)).
- Video coding, `vkGetPhysicalDeviceQueueFamilyProperties2`, `vkCmdPipelineBarrier2` and
  `vkQueueSubmit2`.
- External semaphores, calibrated timestamps and sampler YCbCr conversion.

Added:

- Wrappers for `vkGetImageSubresourceLayout`, `vkCmdClearColorImage`,
  `vkGetMemoryFdPropertiesKHR` ([pull request](https://github.com/gogpu/wgpu/pull/376)),
  `vkCmdPushConstants` ([pull request](https://github.com/gogpu/wgpu/pull/377)) and
  `vkGetQueryPoolResults`.
- Core structure types and format values that `const_gen.go` leaves out
  ([pull request](https://github.com/gogpu/wgpu/pull/375)), in `const_lysui.go` and
  `const_decode_lysui.go`.
- The H.264, H.265, AV1 and VP9 StdVideo structures, laid out as the Vulkan headers lay
  them out, in place of opaque arrays (`stdvideo_*.go`).

About 60 other extension constants in `const_gen.go` still have wrong values. Check one
against the Vulkan headers before you use it.
