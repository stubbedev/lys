# Test data

`vp9-resize.ivf` is a VP9 stream whose frames change size without a key frame: 15 frames of
432x240, 20 of 324x180 and 7 of 432x240. It is written by vpxenc of libvpx 1.16.0, which the
dev shell does not have:

```sh
ffmpeg -f lavfi -i "testsrc2=size=432x240:rate=5,noise=alls=40:allf=t,trim=end_frame=18[a];color=gray:size=432x240:rate=5,trim=end_frame=24[b];[a][b]concat" -pix_fmt yuv420p in.y4m
vpxenc --codec=vp9 --ivf --rt --cpu-used=8 --passes=1 --end-usage=cbr --target-bitrate=8 --resize-allowed=1 --lag-in-frames=0 --kf-max-dist=9999 --drop-frame=0 --buf-sz=1000 --buf-initial-sz=500 --buf-optimal-sz=600 -o vp9-resize.ivf in.y4m
```

Another version of libvpx or ffmpeg may change size at other frames. The test checks that
the stream has both changes.
