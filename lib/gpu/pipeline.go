package gpu

import (
	"fmt"
	"math"
	"runtime"
	"slices"
	"unsafe"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/lib/third_party/vk"
)

// maxSurfaces bounds the surfaces sampled at once, one descriptor set
// each: targets, layers and upload pages.
const maxSurfaces = 1024

// pipelines are what drawing primitives needs, made once per device:
// the render pass every surface draws in, the primitive pipelines
// (primSpecs'), and the descriptor plumbing.
type pipelines struct {
	pass       vk.RenderPass
	primLayout vk.DescriptorSetLayout
	texLayout  vk.DescriptorSetLayout
	layout     vk.PipelineLayout
	prim       [len(primSpecs)]vk.Pipeline
	sampler    vk.Sampler
	descPool   vk.DescriptorPool
	primVert   vk.ShaderModule
	primFrags  [len(primKinds)]vk.ShaderModule
}

func (d *Device) createPipelines() error {
	steps := []func() error{d.createPass, d.createLayouts, d.createDescriptors, d.createPrimPipelines}
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

// createPass is the render pass: one color attachment kept across the
// pass, so a frame's draws land over what the surface holds.
func (d *Device) createPass() error {
	var err error
	d.pass, err = d.renderPass(surfaceFormat, vk.AttachmentLoadOpLoad)
	return err
}

func (d *Device) renderPass(format vk.Format, load vk.AttachmentLoadOp) (vk.RenderPass, error) {
	att := vk.AttachmentDescription{
		Format: format, Samples: vk.SampleCount1Bit,
		LoadOp: load, StoreOp: vk.AttachmentStoreOpStore,
		StencilLoadOp: vk.AttachmentLoadOpDontCare, StencilStoreOp: vk.AttachmentStoreOpDontCare,
		InitialLayout: vk.ImageLayoutColorAttachmentOptimal, FinalLayout: vk.ImageLayoutColorAttachmentOptimal,
	}
	ref := vk.AttachmentReference{Attachment: 0, Layout: vk.ImageLayoutColorAttachmentOptimal}
	sub := vk.SubpassDescription{PipelineBindPoint: vk.PipelineBindPointGraphics, ColorAttachmentCount: 1, PColorAttachments: &ref}
	rci := vk.RenderPassCreateInfo{SType: vk.StructureTypeRenderPassCreateInfo, AttachmentCount: 1, PAttachments: &att, SubpassCount: 1, PSubpasses: &sub}
	var pass vk.RenderPass
	if r := d.cmds.CreateRenderPass(d.device, &rci, nil, &pass); r != vk.Success {
		return 0, fmt.Errorf("gpu: vkCreateRenderPass: %w", resultError(r))
	}
	return pass, nil
}

// createLayouts makes set 0 (the frame's primitives), sets 1 and 2
// (the sampled surfaces: a layer copy and the other layer or mask an
// in-place layer call reads) and the push constant (the target size).
func (d *Device) createLayouts() error {
	both := vk.ShaderStageFlags(vk.ShaderStageVertexBit | vk.ShaderStageFragmentBit)
	prim := [2]vk.DescriptorSetLayoutBinding{
		{Binding: 0, DescriptorType: vk.DescriptorTypeStorageBuffer, DescriptorCount: 1, StageFlags: vk.ShaderStageFlags(vk.ShaderStageVertexBit)},
		{Binding: 1, DescriptorType: vk.DescriptorTypeStorageBuffer, DescriptorCount: 1, StageFlags: vk.ShaderStageFlags(vk.ShaderStageFragmentBit)},
	}
	pci := vk.DescriptorSetLayoutCreateInfo{SType: vk.StructureTypeDescriptorSetLayoutCreateInfo, BindingCount: 2, PBindings: &prim[0]}
	if r := d.cmds.CreateDescriptorSetLayout(d.device, &pci, nil, &d.primLayout); r != vk.Success {
		return fmt.Errorf("gpu: vkCreateDescriptorSetLayout (primitives): %w", resultError(r))
	}
	tex := vk.DescriptorSetLayoutBinding{Binding: 0, DescriptorType: vk.DescriptorTypeCombinedImageSampler, DescriptorCount: 1, StageFlags: vk.ShaderStageFlags(vk.ShaderStageFragmentBit)}
	tci := vk.DescriptorSetLayoutCreateInfo{SType: vk.StructureTypeDescriptorSetLayoutCreateInfo, BindingCount: 1, PBindings: &tex}
	if r := d.cmds.CreateDescriptorSetLayout(d.device, &tci, nil, &d.texLayout); r != vk.Success {
		return fmt.Errorf("gpu: vkCreateDescriptorSetLayout (texture): %w", resultError(r))
	}
	sets := [3]vk.DescriptorSetLayout{d.primLayout, d.texLayout, d.texLayout}
	push := vk.PushConstantRange{StageFlags: both, Size: uint32(unsafe.Sizeof(frameConstants{}))}
	lci := vk.PipelineLayoutCreateInfo{SType: vk.StructureTypePipelineLayoutCreateInfo, SetLayoutCount: 3, PSetLayouts: &sets[0], PushConstantRangeCount: 1, PPushConstantRanges: &push}
	if r := d.cmds.CreatePipelineLayout(d.device, &lci, nil, &d.layout); r != vk.Success {
		return fmt.Errorf("gpu: vkCreatePipelineLayout: %w", resultError(r))
	}
	return nil
}

// frameConstants is the push constant block, prim.glsl's Frame: the
// size of the surface drawn into, the device origins of it and of the
// two textures bound, and the rounded clip's device box and radii, the
// box empty for none.
type frameConstants struct {
	w, h, ox, oy, t1x, t1y, t2x, t2y float32
	round, radii                     [4]float32
}

func (d *Device) createDescriptors() error {
	sci := vk.SamplerCreateInfo{
		SType: vk.StructureTypeSamplerCreateInfo, MagFilter: vk.FilterNearest, MinFilter: vk.FilterNearest,
		MipmapMode:   vk.SamplerMipmapModeNearest,
		AddressModeU: vk.SamplerAddressModeClampToEdge, AddressModeV: vk.SamplerAddressModeClampToEdge, AddressModeW: vk.SamplerAddressModeClampToEdge,
	}
	if r := d.cmds.CreateSampler(d.device, &sci, nil, &d.sampler); r != vk.Success {
		return fmt.Errorf("gpu: vkCreateSampler: %w", resultError(r))
	}
	sizes := [2]vk.DescriptorPoolSize{
		{Type: vk.DescriptorTypeStorageBuffer, DescriptorCount: 2 * maxFrameBuffers},
		{Type: vk.DescriptorTypeCombinedImageSampler, DescriptorCount: maxSurfaces},
	}
	dci := vk.DescriptorPoolCreateInfo{
		SType: vk.StructureTypeDescriptorPoolCreateInfo, Flags: vk.DescriptorPoolCreateFlags(vk.DescriptorPoolCreateFreeDescriptorSetBit),
		MaxSets: maxSurfaces + maxFrameBuffers, PoolSizeCount: 2, PPoolSizes: &sizes[0],
	}
	if r := d.cmds.CreateDescriptorPool(d.device, &dci, nil, &d.descPool); r != vk.Success {
		return fmt.Errorf("gpu: vkCreateDescriptorPool: %w", resultError(r))
	}
	return nil
}

func (d *Device) allocateSet(layout vk.DescriptorSetLayout) (vk.DescriptorSet, error) {
	ai := vk.DescriptorSetAllocateInfo{SType: vk.StructureTypeDescriptorSetAllocateInfo, DescriptorPool: d.descPool, DescriptorSetCount: 1, PSetLayouts: &layout}
	var set vk.DescriptorSet
	if r := d.cmds.AllocateDescriptorSets(d.device, &ai, &set); r != vk.Success {
		return 0, fmt.Errorf("gpu: vkAllocateDescriptorSets: %d (more than %d surfaces?)", r, maxSurfaces)
	}
	return set, nil
}

// textureSet is a set 1 sampling view.
func (d *Device) textureSet(view vk.ImageView) (vk.DescriptorSet, error) {
	set, err := d.allocateSet(d.texLayout)
	if err != nil {
		return 0, err
	}
	ii := vk.DescriptorImageInfo{Sampler: d.sampler, ImageView: view, ImageLayout: vk.ImageLayoutShaderReadOnlyOptimal}
	w := vk.WriteDescriptorSet{SType: vk.StructureTypeWriteDescriptorSet, DstSet: set, DescriptorCount: 1, DescriptorType: vk.DescriptorTypeCombinedImageSampler, PImageInfo: &ii}
	d.cmds.UpdateDescriptorSets(d.device, 1, &w, 0, nil)
	return set, nil
}

// bindPrims points fb's set 0 at its primitive buffer and the word
// buffer (gradient stops) primitives index into. No submission may hold
// fb.
func (d *Device) bindPrims(fb *frameBuffers) {
	prims, words := fb.prims, fb.words
	bi := [2]vk.DescriptorBufferInfo{
		{Buffer: prims.buf, Range: vk.DeviceSize(len(prims.mapped))},
		{Buffer: words.buf, Range: vk.DeviceSize(len(words.mapped))},
	}
	w := [2]vk.WriteDescriptorSet{
		{SType: vk.StructureTypeWriteDescriptorSet, DstSet: fb.set, DstBinding: 0, DescriptorCount: 1, DescriptorType: vk.DescriptorTypeStorageBuffer, PBufferInfo: &bi[0]},
		{SType: vk.StructureTypeWriteDescriptorSet, DstSet: fb.set, DstBinding: 1, DescriptorCount: 1, DescriptorType: vk.DescriptorTypeStorageBuffer, PBufferInfo: &bi[1]},
	}
	d.cmds.UpdateDescriptorSets(d.device, 2, &w[0], 0, nil)
}

func (d *Device) shaderModule(spv []byte) (vk.ShaderModule, error) {
	if len(spv)%4 != 0 {
		return 0, fmt.Errorf("gpu: a SPIR-V module of %d bytes is not whole words", len(spv))
	}
	words := make([]uint32, len(spv)/4)
	copy(memory.BorrowBytes(words), spv)
	ci := vk.ShaderModuleCreateInfo{SType: vk.StructureTypeShaderModuleCreateInfo, CodeSize: uintptr(len(spv)), PCode: &words[0]}
	var m vk.ShaderModule
	r := d.cmds.CreateShaderModule(d.device, &ci, nil, &m)
	runtime.KeepAlive(words)
	if r != vk.Success {
		return 0, fmt.Errorf("gpu: vkCreateShaderModule: %w", resultError(r))
	}
	return m, nil
}

// createPrimPipelines makes the primitive pipelines (primSpecs).
func (d *Device) createPrimPipelines() error {
	var err error
	if d.primVert, err = d.shaderModule(primVert); err != nil {
		return err
	}
	for i, kind := range primKinds {
		if d.primFrags[i], err = d.shaderModule(primFragCode(kind)); err != nil {
			return err
		}
	}
	for i, spec := range primSpecs {
		blend := blendOver
		if spec.pipe == pipeReplace {
			blend = blendNone
		}
		frag := d.primFrags[slices.Index(primKinds[:], spec.kind)]
		if d.prim[i], err = d.graphicsPipeline([2]vk.ShaderModule{d.primVert, frag}, d.layout, d.pass, blend); err != nil {
			return err
		}
	}
	return nil
}

const rgbaMask = vk.ColorComponentFlags(vk.ColorComponentRBit | vk.ColorComponentGBit | vk.ColorComponentBBit | vk.ColorComponentABit)

var blendNone = vk.PipelineColorBlendAttachmentState{ColorWriteMask: rgbaMask}

var blendOver = vk.PipelineColorBlendAttachmentState{
	BlendEnable: vk.True, ColorWriteMask: rgbaMask,
	SrcColorBlendFactor: vk.BlendFactorOne, DstColorBlendFactor: vk.BlendFactorOneMinusSrcAlpha, ColorBlendOp: vk.BlendOpAdd,
	SrcAlphaBlendFactor: vk.BlendFactorOne, DstAlphaBlendFactor: vk.BlendFactorOneMinusSrcAlpha, AlphaBlendOp: vk.BlendOpAdd,
}

func (d *Device) graphicsPipeline(modules [2]vk.ShaderModule, layout vk.PipelineLayout, pass vk.RenderPass, blend vk.PipelineColorBlendAttachmentState) (vk.Pipeline, error) {
	return d.specializedPipeline(modules, layout, pass, blend, nil)
}

// specializedPipeline is graphicsPipeline with the fragment shader's
// constants set by spec (nil for their defaults).
func (d *Device) specializedPipeline(modules [2]vk.ShaderModule, layout vk.PipelineLayout, pass vk.RenderPass, blend vk.PipelineColorBlendAttachmentState, spec *vk.SpecializationInfo) (vk.Pipeline, error) {
	var pin runtime.Pinner
	defer pin.Unpin()
	main := cstr(&pin, "main")
	stages := [2]vk.PipelineShaderStageCreateInfo{
		{SType: vk.StructureTypePipelineShaderStageCreateInfo, Stage: vk.ShaderStageVertexBit, Module: modules[0], PName: main},
		{SType: vk.StructureTypePipelineShaderStageCreateInfo, Stage: vk.ShaderStageFragmentBit, Module: modules[1], PName: main, PSpecializationInfo: spec},
	}
	vin := vk.PipelineVertexInputStateCreateInfo{SType: vk.StructureTypePipelineVertexInputStateCreateInfo}
	asm := vk.PipelineInputAssemblyStateCreateInfo{SType: vk.StructureTypePipelineInputAssemblyStateCreateInfo, Topology: vk.PrimitiveTopologyTriangleStrip}
	vps := vk.PipelineViewportStateCreateInfo{SType: vk.StructureTypePipelineViewportStateCreateInfo, ViewportCount: 1, ScissorCount: 1}
	ras := vk.PipelineRasterizationStateCreateInfo{
		SType: vk.StructureTypePipelineRasterizationStateCreateInfo, PolygonMode: vk.PolygonModeFill,
		CullMode: vk.CullModeFlags(vk.CullModeNone), FrontFace: vk.FrontFaceCounterClockwise, LineWidth: 1,
	}
	ms := vk.PipelineMultisampleStateCreateInfo{SType: vk.StructureTypePipelineMultisampleStateCreateInfo, RasterizationSamples: vk.SampleCount1Bit}
	dyn := [2]vk.DynamicState{vk.DynamicStateViewport, vk.DynamicStateScissor}
	ds := vk.PipelineDynamicStateCreateInfo{SType: vk.StructureTypePipelineDynamicStateCreateInfo, DynamicStateCount: 2, PDynamicStates: &dyn[0]}
	cb := vk.PipelineColorBlendStateCreateInfo{SType: vk.StructureTypePipelineColorBlendStateCreateInfo, AttachmentCount: 1, PAttachments: &blend}
	gci := vk.GraphicsPipelineCreateInfo{
		SType: vk.StructureTypeGraphicsPipelineCreateInfo, StageCount: 2, PStages: &stages[0],
		PVertexInputState: &vin, PInputAssemblyState: &asm, PViewportState: &vps, PRasterizationState: &ras,
		PMultisampleState: &ms, PColorBlendState: &cb, PDynamicState: &ds, Layout: layout, RenderPass: pass,
	}
	var p vk.Pipeline
	d.prep.builds.Add(1)
	if r := d.cmds.CreateGraphicsPipelines(d.device, d.prep.cache, 1, &gci, nil, &p); r != vk.Success {
		return 0, fmt.Errorf("gpu: vkCreateGraphicsPipelines: %w", resultError(r))
	}
	return p, nil
}

// pipe names how a prim's color meets the surface's.
type pipe uint8

const (
	// pipeOver blends the color over the surface (source-over).
	pipeOver pipe = iota
	// pipeReplace writes the color as is.
	pipeReplace
)

// kindAny stands for every kind: a draw of several, and the fragment
// shader that draws them all.
const kindAny = math.MaxUint32

// primKinds are the kinds the primitive fragment shader is compiled
// for: prim.frag as it is for kindAny, and with KIND, optimized, for
// each other (shaders.go). A shader of one kind holds only that kind's
// code, where a CPU driver such as lavapipe runs every kind's on each
// pixel it shades: there a clear of a whole 2880x1800 surface costs a
// quarter of what it does through the shader of every kind, and the
// pipeline compiles in a thirtieth of the time. The kinds with shaders
// of their own are those a draw spreads over a whole surface alone:
// clears and fills, layers and pages composited, and cross-fades.
var primKinds = [...]uint32{kindAny, kindRect, kindTexture, kindCrossFade, kindCrossFadeOver}

// primFragCode is the fragment shader for kind, one of primKinds.
func primFragCode(kind uint32) []byte {
	switch kind {
	case kindAny:
		return primFrag
	case kindRect:
		return primRectFrag
	case kindTexture:
		return primTextureFrag
	case kindCrossFade:
		return primCrossFadeFrag
	case kindCrossFadeOver:
		return primCrossFadeOverFrag
	}
	panic(fmt.Sprintf("gpu: no primitive fragment shader for kind %d", kind))
}

// primSpecs are the primitive pipelines: each pipe's of every kind, and
// for a draw whose prims are all of one of primKinds, the pipe's of it.
var primSpecs = [...]struct {
	pipe pipe
	kind uint32
}{
	{pipeOver, kindAny},
	{pipeReplace, kindAny},
	{pipeOver, kindRect},
	{pipeReplace, kindRect},
	{pipeOver, kindTexture},
	{pipeReplace, kindTexture},
	{pipeOver, kindCrossFadeOver},
	{pipeReplace, kindCrossFade},
}

// primPipeline is the pipeline that draws prims through pp: the one of
// kind where there is one, else pp's of every kind. kind is kindAny for
// a draw of several kinds.
func (d *Device) primPipeline(pp pipe, kind uint32) vk.Pipeline {
	return d.prim[primSpec(pp, kind)]
}

// primSpec is primPipeline's index in primSpecs.
func primSpec(pp pipe, kind uint32) int {
	for i, spec := range primSpecs {
		if spec.pipe == pp && spec.kind == kind {
			return i
		}
	}
	if kind == kindAny {
		panic(fmt.Sprintf("gpu: no primitive pipeline of every kind for pipe %d", pp))
	}
	return primSpec(pp, kindAny)
}

func (d *Device) destroyPipelines() {
	c, dev := d.cmds, d.device
	for _, p := range d.prim {
		if p != 0 {
			c.DestroyPipeline(dev, p, nil)
		}
	}
	for _, m := range append(d.primFrags[:], d.primVert) {
		if m != 0 {
			c.DestroyShaderModule(dev, m, nil)
		}
	}
	if d.descPool != 0 {
		c.DestroyDescriptorPool(dev, d.descPool, nil)
	}
	if d.sampler != 0 {
		c.DestroySampler(dev, d.sampler, nil)
	}
	if d.layout != 0 {
		c.DestroyPipelineLayout(dev, d.layout, nil)
	}
	for _, l := range []vk.DescriptorSetLayout{d.primLayout, d.texLayout} {
		if l != 0 {
			c.DestroyDescriptorSetLayout(dev, l, nil)
		}
	}
	if d.pass != 0 {
		c.DestroyRenderPass(dev, d.pass, nil)
	}
}
