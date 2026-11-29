package itx

func iclip(v, mn, mx int32) int32 {
	return min(max(v, mn), mx)
}

func invDct4Internal(c []int32, stride int, mn, mx int32, tx64 bool) {
	in0, in1 := c[0*stride], c[1*stride]
	var t0, t1, t2, t3 int32
	if tx64 {
		t1 = (in0*181 + 128) >> 8
		t0 = t1
		t2 = (in1*1567 + 2048) >> 12
		t3 = (in1*3784 + 2048) >> 12
	} else {
		in2, in3 := c[2*stride], c[3*stride]
		t0 = ((in0+in2)*181 + 128) >> 8
		t1 = ((in0-in2)*181 + 128) >> 8
		t2 = ((in1*1567 - in3*(3784-4096) + 2048) >> 12) - in3
		t3 = ((in1*(3784-4096) + in3*1567 + 2048) >> 12) + in1
	}
	c[0*stride] = iclip(t0+t3, mn, mx)
	c[1*stride] = iclip(t1+t2, mn, mx)
	c[2*stride] = iclip(t1-t2, mn, mx)
	c[3*stride] = iclip(t0-t3, mn, mx)
}

func invDct4(c []int32, stride int, mn, mx int32) {
	invDct4Internal(c, stride, mn, mx, false)
}

func invDct8Internal(c []int32, stride int, mn, mx int32, tx64 bool) {
	invDct4Internal(c, stride<<1, mn, mx, tx64)
	in1, in3 := c[1*stride], c[3*stride]
	var t4a, t5a, t6a, t7a int32
	if tx64 {
		t4a = (in1*799 + 2048) >> 12
		t5a = (in3*-2276 + 2048) >> 12
		t6a = (in3*3406 + 2048) >> 12
		t7a = (in1*4017 + 2048) >> 12
	} else {
		in5, in7 := c[5*stride], c[7*stride]
		t4a = ((in1*799 - in7*(4017-4096) + 2048) >> 12) - in7
		t5a = (in5*1703 - in3*1138 + 1024) >> 11
		t6a = (in5*1138 + in3*1703 + 1024) >> 11
		t7a = ((in1*(4017-4096) + in7*799 + 2048) >> 12) + in1
	}
	t4 := iclip(t4a+t5a, mn, mx)
	t5a = iclip(t4a-t5a, mn, mx)
	t7 := iclip(t7a+t6a, mn, mx)
	t6a = iclip(t7a-t6a, mn, mx)
	t5 := ((t6a-t5a)*181 + 128) >> 8
	t6 := ((t6a+t5a)*181 + 128) >> 8
	t0 := c[0*stride]
	t1 := c[2*stride]
	t2 := c[4*stride]
	t3 := c[6*stride]
	c[0*stride] = iclip(t0+t7, mn, mx)
	c[1*stride] = iclip(t1+t6, mn, mx)
	c[2*stride] = iclip(t2+t5, mn, mx)
	c[3*stride] = iclip(t3+t4, mn, mx)
	c[4*stride] = iclip(t3-t4, mn, mx)
	c[5*stride] = iclip(t2-t5, mn, mx)
	c[6*stride] = iclip(t1-t6, mn, mx)
	c[7*stride] = iclip(t0-t7, mn, mx)
}

func invDct8(c []int32, stride int, mn, mx int32) {
	invDct8Internal(c, stride, mn, mx, false)
}

func invDct16Internal(c []int32, stride int, mn, mx int32, tx64 bool) {
	invDct8Internal(c, stride<<1, mn, mx, tx64)
	in1, in3 := c[1*stride], c[3*stride]
	in5, in7 := c[5*stride], c[7*stride]
	var t8a, t9a, t10a, t11a, t12a, t13a, t14a, t15a int32
	if tx64 {
		t8a = (in1*401 + 2048) >> 12
		t9a = (in7*-2598 + 2048) >> 12
		t10a = (in5*1931 + 2048) >> 12
		t11a = (in3*-1189 + 2048) >> 12
		t12a = (in3*3920 + 2048) >> 12
		t13a = (in5*3612 + 2048) >> 12
		t14a = (in7*3166 + 2048) >> 12
		t15a = (in1*4076 + 2048) >> 12
	} else {
		in9, in11 := c[9*stride], c[11*stride]
		in13, in15 := c[13*stride], c[15*stride]
		t8a = ((in1*401 - in15*(4076-4096) + 2048) >> 12) - in15
		t9a = (in9*1583 - in7*1299 + 1024) >> 11
		t10a = ((in5*1931 - in11*(3612-4096) + 2048) >> 12) - in11
		t11a = ((in13*(3920-4096) - in3*1189 + 2048) >> 12) + in13
		t12a = ((in13*1189 + in3*(3920-4096) + 2048) >> 12) + in3
		t13a = ((in5*(3612-4096) + in11*1931 + 2048) >> 12) + in5
		t14a = (in9*1299 + in7*1583 + 1024) >> 11
		t15a = ((in1*(4076-4096) + in15*401 + 2048) >> 12) + in1
	}
	t8 := iclip(t8a+t9a, mn, mx)
	t9 := iclip(t8a-t9a, mn, mx)
	t10 := iclip(t11a-t10a, mn, mx)
	t11 := iclip(t11a+t10a, mn, mx)
	t12 := iclip(t12a+t13a, mn, mx)
	t13 := iclip(t12a-t13a, mn, mx)
	t14 := iclip(t15a-t14a, mn, mx)
	t15 := iclip(t15a+t14a, mn, mx)
	t9a = ((t14*1567 - t9*(3784-4096) + 2048) >> 12) - t9
	t14a = ((t14*(3784-4096) + t9*1567 + 2048) >> 12) + t14
	t10a = ((-(t13*(3784-4096) + t10*1567) + 2048) >> 12) - t13
	t13a = ((t13*1567 - t10*(3784-4096) + 2048) >> 12) - t10
	t8a = iclip(t8+t11, mn, mx)
	t9 = iclip(t9a+t10a, mn, mx)
	t10 = iclip(t9a-t10a, mn, mx)
	t11a = iclip(t8-t11, mn, mx)
	t12a = iclip(t15-t12, mn, mx)
	t13 = iclip(t14a-t13a, mn, mx)
	t14 = iclip(t14a+t13a, mn, mx)
	t15a = iclip(t15+t12, mn, mx)
	t10a = ((t13-t10)*181 + 128) >> 8
	t13a = ((t13+t10)*181 + 128) >> 8
	t11 = ((t12a-t11a)*181 + 128) >> 8
	t12 = ((t12a+t11a)*181 + 128) >> 8
	t0 := c[0*stride]
	t1 := c[2*stride]
	t2 := c[4*stride]
	t3 := c[6*stride]
	t4 := c[8*stride]
	t5 := c[10*stride]
	t6 := c[12*stride]
	t7 := c[14*stride]
	c[0*stride] = iclip(t0+t15a, mn, mx)
	c[1*stride] = iclip(t1+t14, mn, mx)
	c[2*stride] = iclip(t2+t13a, mn, mx)
	c[3*stride] = iclip(t3+t12, mn, mx)
	c[4*stride] = iclip(t4+t11, mn, mx)
	c[5*stride] = iclip(t5+t10a, mn, mx)
	c[6*stride] = iclip(t6+t9, mn, mx)
	c[7*stride] = iclip(t7+t8a, mn, mx)
	c[8*stride] = iclip(t7-t8a, mn, mx)
	c[9*stride] = iclip(t6-t9, mn, mx)
	c[10*stride] = iclip(t5-t10a, mn, mx)
	c[11*stride] = iclip(t4-t11, mn, mx)
	c[12*stride] = iclip(t3-t12, mn, mx)
	c[13*stride] = iclip(t2-t13a, mn, mx)
	c[14*stride] = iclip(t1-t14, mn, mx)
	c[15*stride] = iclip(t0-t15a, mn, mx)
}

func invDct16(c []int32, stride int, mn, mx int32) {
	invDct16Internal(c, stride, mn, mx, false)
}

func invDct32Internal(c []int32, stride int, mn, mx int32, tx64 bool) {
	invDct16Internal(c, stride<<1, mn, mx, tx64)
	in1, in3 := c[1*stride], c[3*stride]
	in5, in7 := c[5*stride], c[7*stride]
	in9, in11 := c[9*stride], c[11*stride]
	in13, in15 := c[13*stride], c[15*stride]
	var t16a, t17a, t18a, t19a, t20a, t21a, t22a, t23a int32
	var t24a, t25a, t26a, t27a, t28a, t29a, t30a, t31a int32
	if tx64 {
		t16a = (in1*201 + 2048) >> 12
		t17a = (in15*-2751 + 2048) >> 12
		t18a = (in9*1751 + 2048) >> 12
		t19a = (in7*-1380 + 2048) >> 12
		t20a = (in5*995 + 2048) >> 12
		t21a = (in11*-2106 + 2048) >> 12
		t22a = (in13*2440 + 2048) >> 12
		t23a = (in3*-601 + 2048) >> 12
		t24a = (in3*4052 + 2048) >> 12
		t25a = (in13*3290 + 2048) >> 12
		t26a = (in11*3513 + 2048) >> 12
		t27a = (in5*3973 + 2048) >> 12
		t28a = (in7*3857 + 2048) >> 12
		t29a = (in9*3703 + 2048) >> 12
		t30a = (in15*3035 + 2048) >> 12
		t31a = (in1*4091 + 2048) >> 12
	} else {
		in17, in19 := c[17*stride], c[19*stride]
		in21, in23 := c[21*stride], c[23*stride]
		in25, in27 := c[25*stride], c[27*stride]
		in29, in31 := c[29*stride], c[31*stride]
		t16a = ((in1*201 - in31*(4091-4096) + 2048) >> 12) - in31
		t17a = ((in17*(3035-4096) - in15*2751 + 2048) >> 12) + in17
		t18a = ((in9*1751 - in23*(3703-4096) + 2048) >> 12) - in23
		t19a = ((in25*(3857-4096) - in7*1380 + 2048) >> 12) + in25
		t20a = ((in5*995 - in27*(3973-4096) + 2048) >> 12) - in27
		t21a = ((in21*(3513-4096) - in11*2106 + 2048) >> 12) + in21
		t22a = (in13*1220 - in19*1645 + 1024) >> 11
		t23a = ((in29*(4052-4096) - in3*601 + 2048) >> 12) + in29
		t24a = ((in29*601 + in3*(4052-4096) + 2048) >> 12) + in3
		t25a = (in13*1645 + in19*1220 + 1024) >> 11
		t26a = ((in21*2106 + in11*(3513-4096) + 2048) >> 12) + in11
		t27a = ((in5*(3973-4096) + in27*995 + 2048) >> 12) + in5
		t28a = ((in25*1380 + in7*(3857-4096) + 2048) >> 12) + in7
		t29a = ((in9*(3703-4096) + in23*1751 + 2048) >> 12) + in9
		t30a = ((in17*2751 + in15*(3035-4096) + 2048) >> 12) + in15
		t31a = ((in1*(4091-4096) + in31*201 + 2048) >> 12) + in1
	}
	t16 := iclip(t16a+t17a, mn, mx)
	t17 := iclip(t16a-t17a, mn, mx)
	t18 := iclip(t19a-t18a, mn, mx)
	t19 := iclip(t19a+t18a, mn, mx)
	t20 := iclip(t20a+t21a, mn, mx)
	t21 := iclip(t20a-t21a, mn, mx)
	t22 := iclip(t23a-t22a, mn, mx)
	t23 := iclip(t23a+t22a, mn, mx)
	t24 := iclip(t24a+t25a, mn, mx)
	t25 := iclip(t24a-t25a, mn, mx)
	t26 := iclip(t27a-t26a, mn, mx)
	t27 := iclip(t27a+t26a, mn, mx)
	t28 := iclip(t28a+t29a, mn, mx)
	t29 := iclip(t28a-t29a, mn, mx)
	t30 := iclip(t31a-t30a, mn, mx)
	t31 := iclip(t31a+t30a, mn, mx)
	t17a = ((t30*799 - t17*(4017-4096) + 2048) >> 12) - t17
	t30a = ((t30*(4017-4096) + t17*799 + 2048) >> 12) + t30
	t18a = ((-(t29*(4017-4096) + t18*799) + 2048) >> 12) - t29
	t29a = ((t29*799 - t18*(4017-4096) + 2048) >> 12) - t18
	t21a = (t26*1703 - t21*1138 + 1024) >> 11
	t26a = (t26*1138 + t21*1703 + 1024) >> 11
	t22a = (-(t25*1138 + t22*1703) + 1024) >> 11
	t25a = (t25*1703 - t22*1138 + 1024) >> 11
	t16a = iclip(t16+t19, mn, mx)
	t17 = iclip(t17a+t18a, mn, mx)
	t18 = iclip(t17a-t18a, mn, mx)
	t19a = iclip(t16-t19, mn, mx)
	t20a = iclip(t23-t20, mn, mx)
	t21 = iclip(t22a-t21a, mn, mx)
	t22 = iclip(t22a+t21a, mn, mx)
	t23a = iclip(t23+t20, mn, mx)
	t24a = iclip(t24+t27, mn, mx)
	t25 = iclip(t25a+t26a, mn, mx)
	t26 = iclip(t25a-t26a, mn, mx)
	t27a = iclip(t24-t27, mn, mx)
	t28a = iclip(t31-t28, mn, mx)
	t29 = iclip(t30a-t29a, mn, mx)
	t30 = iclip(t30a+t29a, mn, mx)
	t31a = iclip(t31+t28, mn, mx)
	t18a = ((t29*1567 - t18*(3784-4096) + 2048) >> 12) - t18
	t29a = ((t29*(3784-4096) + t18*1567 + 2048) >> 12) + t29
	t19 = ((t28a*1567 - t19a*(3784-4096) + 2048) >> 12) - t19a
	t28 = ((t28a*(3784-4096) + t19a*1567 + 2048) >> 12) + t28a
	t20 = ((-(t27a*(3784-4096) + t20a*1567) + 2048) >> 12) - t27a
	t27 = ((t27a*1567 - t20a*(3784-4096) + 2048) >> 12) - t20a
	t21a = ((-(t26*(3784-4096) + t21*1567) + 2048) >> 12) - t26
	t26a = ((t26*1567 - t21*(3784-4096) + 2048) >> 12) - t21
	t16 = iclip(t16a+t23a, mn, mx)
	t17a = iclip(t17+t22, mn, mx)
	t18 = iclip(t18a+t21a, mn, mx)
	t19a = iclip(t19+t20, mn, mx)
	t20a = iclip(t19-t20, mn, mx)
	t21 = iclip(t18a-t21a, mn, mx)
	t22a = iclip(t17-t22, mn, mx)
	t23 = iclip(t16a-t23a, mn, mx)
	t24 = iclip(t31a-t24a, mn, mx)
	t25a = iclip(t30-t25, mn, mx)
	t26 = iclip(t29a-t26a, mn, mx)
	t27a = iclip(t28-t27, mn, mx)
	t28a = iclip(t28+t27, mn, mx)
	t29 = iclip(t29a+t26a, mn, mx)
	t30a = iclip(t30+t25, mn, mx)
	t31 = iclip(t31a+t24a, mn, mx)
	t20 = ((t27a-t20a)*181 + 128) >> 8
	t27 = ((t27a+t20a)*181 + 128) >> 8
	t21a = ((t26-t21)*181 + 128) >> 8
	t26a = ((t26+t21)*181 + 128) >> 8
	t22 = ((t25a-t22a)*181 + 128) >> 8
	t25 = ((t25a+t22a)*181 + 128) >> 8
	t23a = ((t24-t23)*181 + 128) >> 8
	t24a = ((t24+t23)*181 + 128) >> 8
	t0 := c[0*stride]
	t1 := c[2*stride]
	t2 := c[4*stride]
	t3 := c[6*stride]
	t4 := c[8*stride]
	t5 := c[10*stride]
	t6 := c[12*stride]
	t7 := c[14*stride]
	t8 := c[16*stride]
	t9 := c[18*stride]
	t10 := c[20*stride]
	t11 := c[22*stride]
	t12 := c[24*stride]
	t13 := c[26*stride]
	t14 := c[28*stride]
	t15 := c[30*stride]
	c[0*stride] = iclip(t0+t31, mn, mx)
	c[1*stride] = iclip(t1+t30a, mn, mx)
	c[2*stride] = iclip(t2+t29, mn, mx)
	c[3*stride] = iclip(t3+t28a, mn, mx)
	c[4*stride] = iclip(t4+t27, mn, mx)
	c[5*stride] = iclip(t5+t26a, mn, mx)
	c[6*stride] = iclip(t6+t25, mn, mx)
	c[7*stride] = iclip(t7+t24a, mn, mx)
	c[8*stride] = iclip(t8+t23a, mn, mx)
	c[9*stride] = iclip(t9+t22, mn, mx)
	c[10*stride] = iclip(t10+t21a, mn, mx)
	c[11*stride] = iclip(t11+t20, mn, mx)
	c[12*stride] = iclip(t12+t19a, mn, mx)
	c[13*stride] = iclip(t13+t18, mn, mx)
	c[14*stride] = iclip(t14+t17a, mn, mx)
	c[15*stride] = iclip(t15+t16, mn, mx)
	c[16*stride] = iclip(t15-t16, mn, mx)
	c[17*stride] = iclip(t14-t17a, mn, mx)
	c[18*stride] = iclip(t13-t18, mn, mx)
	c[19*stride] = iclip(t12-t19a, mn, mx)
	c[20*stride] = iclip(t11-t20, mn, mx)
	c[21*stride] = iclip(t10-t21a, mn, mx)
	c[22*stride] = iclip(t9-t22, mn, mx)
	c[23*stride] = iclip(t8-t23a, mn, mx)
	c[24*stride] = iclip(t7-t24a, mn, mx)
	c[25*stride] = iclip(t6-t25, mn, mx)
	c[26*stride] = iclip(t5-t26a, mn, mx)
	c[27*stride] = iclip(t4-t27, mn, mx)
	c[28*stride] = iclip(t3-t28a, mn, mx)
	c[29*stride] = iclip(t2-t29, mn, mx)
	c[30*stride] = iclip(t1-t30a, mn, mx)
	c[31*stride] = iclip(t0-t31, mn, mx)
}

func invDct32(c []int32, stride int, mn, mx int32) {
	invDct32Internal(c, stride, mn, mx, false)
}

func invDct64(c []int32, stride int, mn, mx int32) {
	invDct32Internal(c, stride<<1, mn, mx, true)
	in1, in3 := c[1*stride], c[3*stride]
	in5, in7 := c[5*stride], c[7*stride]
	in9, in11 := c[9*stride], c[11*stride]
	in13, in15 := c[13*stride], c[15*stride]
	in17, in19 := c[17*stride], c[19*stride]
	in21, in23 := c[21*stride], c[23*stride]
	in25, in27 := c[25*stride], c[27*stride]
	in29, in31 := c[29*stride], c[31*stride]
	t32a := (in1*101 + 2048) >> 12
	t33a := (in31*-2824 + 2048) >> 12
	t34a := (in17*1660 + 2048) >> 12
	t35a := (in15*-1474 + 2048) >> 12
	t36a := (in9*897 + 2048) >> 12
	t37a := (in23*-2191 + 2048) >> 12
	t38a := (in25*2359 + 2048) >> 12
	t39a := (in7*-700 + 2048) >> 12
	t40a := (in5*501 + 2048) >> 12
	t41a := (in27*-2520 + 2048) >> 12
	t42a := (in21*2019 + 2048) >> 12
	t43a := (in11*-1092 + 2048) >> 12
	t44a := (in13*1285 + 2048) >> 12
	t45a := (in19*-1842 + 2048) >> 12
	t46a := (in29*2675 + 2048) >> 12
	t47a := (in3*-301 + 2048) >> 12
	t48a := (in3*4085 + 2048) >> 12
	t49a := (in29*3102 + 2048) >> 12
	t50a := (in19*3659 + 2048) >> 12
	t51a := (in13*3889 + 2048) >> 12
	t52a := (in11*3948 + 2048) >> 12
	t53a := (in21*3564 + 2048) >> 12
	t54a := (in27*3229 + 2048) >> 12
	t55a := (in5*4065 + 2048) >> 12
	t56a := (in7*4036 + 2048) >> 12
	t57a := (in25*3349 + 2048) >> 12
	t58a := (in23*3461 + 2048) >> 12
	t59a := (in9*3996 + 2048) >> 12
	t60a := (in15*3822 + 2048) >> 12
	t61a := (in17*3745 + 2048) >> 12
	t62a := (in31*2967 + 2048) >> 12
	t63a := (in1*4095 + 2048) >> 12
	t32 := iclip(t32a+t33a, mn, mx)
	t33 := iclip(t32a-t33a, mn, mx)
	t34 := iclip(t35a-t34a, mn, mx)
	t35 := iclip(t35a+t34a, mn, mx)
	t36 := iclip(t36a+t37a, mn, mx)
	t37 := iclip(t36a-t37a, mn, mx)
	t38 := iclip(t39a-t38a, mn, mx)
	t39 := iclip(t39a+t38a, mn, mx)
	t40 := iclip(t40a+t41a, mn, mx)
	t41 := iclip(t40a-t41a, mn, mx)
	t42 := iclip(t43a-t42a, mn, mx)
	t43 := iclip(t43a+t42a, mn, mx)
	t44 := iclip(t44a+t45a, mn, mx)
	t45 := iclip(t44a-t45a, mn, mx)
	t46 := iclip(t47a-t46a, mn, mx)
	t47 := iclip(t47a+t46a, mn, mx)
	t48 := iclip(t48a+t49a, mn, mx)
	t49 := iclip(t48a-t49a, mn, mx)
	t50 := iclip(t51a-t50a, mn, mx)
	t51 := iclip(t51a+t50a, mn, mx)
	t52 := iclip(t52a+t53a, mn, mx)
	t53 := iclip(t52a-t53a, mn, mx)
	t54 := iclip(t55a-t54a, mn, mx)
	t55 := iclip(t55a+t54a, mn, mx)
	t56 := iclip(t56a+t57a, mn, mx)
	t57 := iclip(t56a-t57a, mn, mx)
	t58 := iclip(t59a-t58a, mn, mx)
	t59 := iclip(t59a+t58a, mn, mx)
	t60 := iclip(t60a+t61a, mn, mx)
	t61 := iclip(t60a-t61a, mn, mx)
	t62 := iclip(t63a-t62a, mn, mx)
	t63 := iclip(t63a+t62a, mn, mx)
	t33a = ((t33*(4096-4076) + t62*401 + 2048) >> 12) - t33
	t34a = ((t34*-401 + t61*(4096-4076) + 2048) >> 12) - t61
	t37a = (t37*-1299 + t58*1583 + 1024) >> 11
	t38a = (t38*-1583 + t57*-1299 + 1024) >> 11
	t41a = ((t41*(4096-3612) + t54*1931 + 2048) >> 12) - t41
	t42a = ((t42*-1931 + t53*(4096-3612) + 2048) >> 12) - t53
	t45a = ((t45*-1189 + t50*(3920-4096) + 2048) >> 12) + t50
	t46a = ((t46*(4096-3920) + t49*-1189 + 2048) >> 12) - t46
	t49a = ((t46*-1189 + t49*(3920-4096) + 2048) >> 12) + t49
	t50a = ((t45*(3920-4096) + t50*1189 + 2048) >> 12) + t45
	t53a = ((t42*(4096-3612) + t53*1931 + 2048) >> 12) - t42
	t54a = ((t41*1931 + t54*(3612-4096) + 2048) >> 12) + t54
	t57a = (t38*-1299 + t57*1583 + 1024) >> 11
	t58a = (t37*1583 + t58*1299 + 1024) >> 11
	t61a = ((t34*(4096-4076) + t61*401 + 2048) >> 12) - t34
	t62a = ((t33*401 + t62*(4076-4096) + 2048) >> 12) + t62
	t32a = iclip(t32+t35, mn, mx)
	t33 = iclip(t33a+t34a, mn, mx)
	t34 = iclip(t33a-t34a, mn, mx)
	t35a = iclip(t32-t35, mn, mx)
	t36a = iclip(t39-t36, mn, mx)
	t37 = iclip(t38a-t37a, mn, mx)
	t38 = iclip(t38a+t37a, mn, mx)
	t39a = iclip(t39+t36, mn, mx)
	t40a = iclip(t40+t43, mn, mx)
	t41 = iclip(t41a+t42a, mn, mx)
	t42 = iclip(t41a-t42a, mn, mx)
	t43a = iclip(t40-t43, mn, mx)
	t44a = iclip(t47-t44, mn, mx)
	t45 = iclip(t46a-t45a, mn, mx)
	t46 = iclip(t46a+t45a, mn, mx)
	t47a = iclip(t47+t44, mn, mx)
	t48a = iclip(t48+t51, mn, mx)
	t49 = iclip(t49a+t50a, mn, mx)
	t50 = iclip(t49a-t50a, mn, mx)
	t51a = iclip(t48-t51, mn, mx)
	t52a = iclip(t55-t52, mn, mx)
	t53 = iclip(t54a-t53a, mn, mx)
	t54 = iclip(t54a+t53a, mn, mx)
	t55a = iclip(t55+t52, mn, mx)
	t56a = iclip(t56+t59, mn, mx)
	t57 = iclip(t57a+t58a, mn, mx)
	t58 = iclip(t57a-t58a, mn, mx)
	t59a = iclip(t56-t59, mn, mx)
	t60a = iclip(t63-t60, mn, mx)
	t61 = iclip(t62a-t61a, mn, mx)
	t62 = iclip(t62a+t61a, mn, mx)
	t63a = iclip(t63+t60, mn, mx)
	t34a = ((t34*(4096-4017) + t61*799 + 2048) >> 12) - t34
	t35 = ((t35a*(4096-4017) + t60a*799 + 2048) >> 12) - t35a
	t36 = ((t36a*-799 + t59a*(4096-4017) + 2048) >> 12) - t59a
	t37a = ((t37*-799 + t58*(4096-4017) + 2048) >> 12) - t58
	t42a = (t42*-1138 + t53*1703 + 1024) >> 11
	t43 = (t43a*-1138 + t52a*1703 + 1024) >> 11
	t44 = (t44a*-1703 + t51a*-1138 + 1024) >> 11
	t45a = (t45*-1703 + t50*-1138 + 1024) >> 11
	t50a = (t45*-1138 + t50*1703 + 1024) >> 11
	t51 = (t44a*-1138 + t51a*1703 + 1024) >> 11
	t52 = (t43a*1703 + t52a*1138 + 1024) >> 11
	t53a = (t42*1703 + t53*1138 + 1024) >> 11
	t58a = ((t37*(4096-4017) + t58*799 + 2048) >> 12) - t37
	t59 = ((t36a*(4096-4017) + t59a*799 + 2048) >> 12) - t36a
	t60 = ((t35a*799 + t60a*(4017-4096) + 2048) >> 12) + t60a
	t61a = ((t34*799 + t61*(4017-4096) + 2048) >> 12) + t61
	t32 = iclip(t32a+t39a, mn, mx)
	t33a = iclip(t33+t38, mn, mx)
	t34 = iclip(t34a+t37a, mn, mx)
	t35a = iclip(t35+t36, mn, mx)
	t36a = iclip(t35-t36, mn, mx)
	t37 = iclip(t34a-t37a, mn, mx)
	t38a = iclip(t33-t38, mn, mx)
	t39 = iclip(t32a-t39a, mn, mx)
	t40 = iclip(t47a-t40a, mn, mx)
	t41a = iclip(t46-t41, mn, mx)
	t42 = iclip(t45a-t42a, mn, mx)
	t43a = iclip(t44-t43, mn, mx)
	t44a = iclip(t44+t43, mn, mx)
	t45 = iclip(t45a+t42a, mn, mx)
	t46a = iclip(t46+t41, mn, mx)
	t47 = iclip(t47a+t40a, mn, mx)
	t48 = iclip(t48a+t55a, mn, mx)
	t49a = iclip(t49+t54, mn, mx)
	t50 = iclip(t50a+t53a, mn, mx)
	t51a = iclip(t51+t52, mn, mx)
	t52a = iclip(t51-t52, mn, mx)
	t53 = iclip(t50a-t53a, mn, mx)
	t54a = iclip(t49-t54, mn, mx)
	t55 = iclip(t48a-t55a, mn, mx)
	t56 = iclip(t63a-t56a, mn, mx)
	t57a = iclip(t62-t57, mn, mx)
	t58 = iclip(t61a-t58a, mn, mx)
	t59a = iclip(t60-t59, mn, mx)
	t60a = iclip(t60+t59, mn, mx)
	t61 = iclip(t61a+t58a, mn, mx)
	t62a = iclip(t62+t57, mn, mx)
	t63 = iclip(t63a+t56a, mn, mx)
	t36 = ((t36a*(4096-3784) + t59a*1567 + 2048) >> 12) - t36a
	t37a = ((t37*(4096-3784) + t58*1567 + 2048) >> 12) - t37
	t38 = ((t38a*(4096-3784) + t57a*1567 + 2048) >> 12) - t38a
	t39a = ((t39*(4096-3784) + t56*1567 + 2048) >> 12) - t39
	t40a = ((t40*-1567 + t55*(4096-3784) + 2048) >> 12) - t55
	t41 = ((t41a*-1567 + t54a*(4096-3784) + 2048) >> 12) - t54a
	t42a = ((t42*-1567 + t53*(4096-3784) + 2048) >> 12) - t53
	t43 = ((t43a*-1567 + t52a*(4096-3784) + 2048) >> 12) - t52a
	t52 = ((t43a*(4096-3784) + t52a*1567 + 2048) >> 12) - t43a
	t53a = ((t42*(4096-3784) + t53*1567 + 2048) >> 12) - t42
	t54 = ((t41a*(4096-3784) + t54a*1567 + 2048) >> 12) - t41a
	t55a = ((t40*(4096-3784) + t55*1567 + 2048) >> 12) - t40
	t56a = ((t39*1567 + t56*(3784-4096) + 2048) >> 12) + t56
	t57 = ((t38a*1567 + t57a*(3784-4096) + 2048) >> 12) + t57a
	t58a = ((t37*1567 + t58*(3784-4096) + 2048) >> 12) + t58
	t59 = ((t36a*1567 + t59a*(3784-4096) + 2048) >> 12) + t59a
	t32a = iclip(t32+t47, mn, mx)
	t33 = iclip(t33a+t46a, mn, mx)
	t34a = iclip(t34+t45, mn, mx)
	t35 = iclip(t35a+t44a, mn, mx)
	t36a = iclip(t36+t43, mn, mx)
	t37 = iclip(t37a+t42a, mn, mx)
	t38a = iclip(t38+t41, mn, mx)
	t39 = iclip(t39a+t40a, mn, mx)
	t40 = iclip(t39a-t40a, mn, mx)
	t41a = iclip(t38-t41, mn, mx)
	t42 = iclip(t37a-t42a, mn, mx)
	t43a = iclip(t36-t43, mn, mx)
	t44 = iclip(t35a-t44a, mn, mx)
	t45a = iclip(t34-t45, mn, mx)
	t46 = iclip(t33a-t46a, mn, mx)
	t47a = iclip(t32-t47, mn, mx)
	t48a = iclip(t63-t48, mn, mx)
	t49 = iclip(t62a-t49a, mn, mx)
	t50a = iclip(t61-t50, mn, mx)
	t51 = iclip(t60a-t51a, mn, mx)
	t52a = iclip(t59-t52, mn, mx)
	t53 = iclip(t58a-t53a, mn, mx)
	t54a = iclip(t57-t54, mn, mx)
	t55 = iclip(t56a-t55a, mn, mx)
	t56 = iclip(t56a+t55a, mn, mx)
	t57a = iclip(t57+t54, mn, mx)
	t58 = iclip(t58a+t53a, mn, mx)
	t59a = iclip(t59+t52, mn, mx)
	t60 = iclip(t60a+t51a, mn, mx)
	t61a = iclip(t61+t50, mn, mx)
	t62 = iclip(t62a+t49a, mn, mx)
	t63a = iclip(t63+t48, mn, mx)
	t40a = ((t55-t40)*181 + 128) >> 8
	t41 = ((t54a-t41a)*181 + 128) >> 8
	t42a = ((t53-t42)*181 + 128) >> 8
	t43 = ((t52a-t43a)*181 + 128) >> 8
	t44a = ((t51-t44)*181 + 128) >> 8
	t45 = ((t50a-t45a)*181 + 128) >> 8
	t46a = ((t49-t46)*181 + 128) >> 8
	t47 = ((t48a-t47a)*181 + 128) >> 8
	t48 = ((t47a+t48a)*181 + 128) >> 8
	t49a = ((t46+t49)*181 + 128) >> 8
	t50 = ((t45a+t50a)*181 + 128) >> 8
	t51a = ((t44+t51)*181 + 128) >> 8
	t52 = ((t43a+t52a)*181 + 128) >> 8
	t53a = ((t42+t53)*181 + 128) >> 8
	t54 = ((t41a+t54a)*181 + 128) >> 8
	t55a = ((t40+t55)*181 + 128) >> 8
	t0 := c[0*stride]
	t1 := c[2*stride]
	t2 := c[4*stride]
	t3 := c[6*stride]
	t4 := c[8*stride]
	t5 := c[10*stride]
	t6 := c[12*stride]
	t7 := c[14*stride]
	t8 := c[16*stride]
	t9 := c[18*stride]
	t10 := c[20*stride]
	t11 := c[22*stride]
	t12 := c[24*stride]
	t13 := c[26*stride]
	t14 := c[28*stride]
	t15 := c[30*stride]
	t16 := c[32*stride]
	t17 := c[34*stride]
	t18 := c[36*stride]
	t19 := c[38*stride]
	t20 := c[40*stride]
	t21 := c[42*stride]
	t22 := c[44*stride]
	t23 := c[46*stride]
	t24 := c[48*stride]
	t25 := c[50*stride]
	t26 := c[52*stride]
	t27 := c[54*stride]
	t28 := c[56*stride]
	t29 := c[58*stride]
	t30 := c[60*stride]
	t31 := c[62*stride]
	c[0*stride] = iclip(t0+t63a, mn, mx)
	c[1*stride] = iclip(t1+t62, mn, mx)
	c[2*stride] = iclip(t2+t61a, mn, mx)
	c[3*stride] = iclip(t3+t60, mn, mx)
	c[4*stride] = iclip(t4+t59a, mn, mx)
	c[5*stride] = iclip(t5+t58, mn, mx)
	c[6*stride] = iclip(t6+t57a, mn, mx)
	c[7*stride] = iclip(t7+t56, mn, mx)
	c[8*stride] = iclip(t8+t55a, mn, mx)
	c[9*stride] = iclip(t9+t54, mn, mx)
	c[10*stride] = iclip(t10+t53a, mn, mx)
	c[11*stride] = iclip(t11+t52, mn, mx)
	c[12*stride] = iclip(t12+t51a, mn, mx)
	c[13*stride] = iclip(t13+t50, mn, mx)
	c[14*stride] = iclip(t14+t49a, mn, mx)
	c[15*stride] = iclip(t15+t48, mn, mx)
	c[16*stride] = iclip(t16+t47, mn, mx)
	c[17*stride] = iclip(t17+t46a, mn, mx)
	c[18*stride] = iclip(t18+t45, mn, mx)
	c[19*stride] = iclip(t19+t44a, mn, mx)
	c[20*stride] = iclip(t20+t43, mn, mx)
	c[21*stride] = iclip(t21+t42a, mn, mx)
	c[22*stride] = iclip(t22+t41, mn, mx)
	c[23*stride] = iclip(t23+t40a, mn, mx)
	c[24*stride] = iclip(t24+t39, mn, mx)
	c[25*stride] = iclip(t25+t38a, mn, mx)
	c[26*stride] = iclip(t26+t37, mn, mx)
	c[27*stride] = iclip(t27+t36a, mn, mx)
	c[28*stride] = iclip(t28+t35, mn, mx)
	c[29*stride] = iclip(t29+t34a, mn, mx)
	c[30*stride] = iclip(t30+t33, mn, mx)
	c[31*stride] = iclip(t31+t32a, mn, mx)
	c[32*stride] = iclip(t31-t32a, mn, mx)
	c[33*stride] = iclip(t30-t33, mn, mx)
	c[34*stride] = iclip(t29-t34a, mn, mx)
	c[35*stride] = iclip(t28-t35, mn, mx)
	c[36*stride] = iclip(t27-t36a, mn, mx)
	c[37*stride] = iclip(t26-t37, mn, mx)
	c[38*stride] = iclip(t25-t38a, mn, mx)
	c[39*stride] = iclip(t24-t39, mn, mx)
	c[40*stride] = iclip(t23-t40a, mn, mx)
	c[41*stride] = iclip(t22-t41, mn, mx)
	c[42*stride] = iclip(t21-t42a, mn, mx)
	c[43*stride] = iclip(t20-t43, mn, mx)
	c[44*stride] = iclip(t19-t44a, mn, mx)
	c[45*stride] = iclip(t18-t45, mn, mx)
	c[46*stride] = iclip(t17-t46a, mn, mx)
	c[47*stride] = iclip(t16-t47, mn, mx)
	c[48*stride] = iclip(t15-t48, mn, mx)
	c[49*stride] = iclip(t14-t49a, mn, mx)
	c[50*stride] = iclip(t13-t50, mn, mx)
	c[51*stride] = iclip(t12-t51a, mn, mx)
	c[52*stride] = iclip(t11-t52, mn, mx)
	c[53*stride] = iclip(t10-t53a, mn, mx)
	c[54*stride] = iclip(t9-t54, mn, mx)
	c[55*stride] = iclip(t8-t55a, mn, mx)
	c[56*stride] = iclip(t7-t56, mn, mx)
	c[57*stride] = iclip(t6-t57a, mn, mx)
	c[58*stride] = iclip(t5-t58, mn, mx)
	c[59*stride] = iclip(t4-t59a, mn, mx)
	c[60*stride] = iclip(t3-t60, mn, mx)
	c[61*stride] = iclip(t2-t61a, mn, mx)
	c[62*stride] = iclip(t1-t62, mn, mx)
	c[63*stride] = iclip(t0-t63a, mn, mx)
}

func invAdst4Internal(in []int32, inS int, out []int32, outOff, outS int) {
	in0, in1 := in[0*inS], in[1*inS]
	in2, in3 := in[2*inS], in[3*inS]
	out[outOff+0*outS] = ((1321*in0 + (3803-4096)*in2 + (2482-4096)*in3 + (3344-4096)*in1 + 2048) >> 12) + in2 + in3 + in1
	out[outOff+1*outS] = (((2482-4096)*in0 - 1321*in2 - (3803-4096)*in3 + (3344-4096)*in1 + 2048) >> 12) + in0 - in3 + in1
	out[outOff+2*outS] = (209*(in0-in2+in3) + 128) >> 8
	out[outOff+3*outS] = (((3803-4096)*in0 + (2482-4096)*in2 - 1321*in3 - (3344-4096)*in1 + 2048) >> 12) + in0 + in2 - in1
}

func invAdst8Internal(in []int32, inS int, mn, mx int32, out []int32, outOff, outS int) {
	in0, in1 := in[0*inS], in[1*inS]
	in2, in3 := in[2*inS], in[3*inS]
	in4, in5 := in[4*inS], in[5*inS]
	in6, in7 := in[6*inS], in[7*inS]
	t0a := (((4076-4096)*in7 + 401*in0 + 2048) >> 12) + in7
	t1a := ((401*in7 - (4076-4096)*in0 + 2048) >> 12) - in0
	t2a := (((3612-4096)*in5 + 1931*in2 + 2048) >> 12) + in5
	t3a := ((1931*in5 - (3612-4096)*in2 + 2048) >> 12) - in2
	t4a := (1299*in3 + 1583*in4 + 1024) >> 11
	t5a := (1583*in3 - 1299*in4 + 1024) >> 11
	t6a := ((1189*in1 + (3920-4096)*in6 + 2048) >> 12) + in6
	t7a := (((3920-4096)*in1 - 1189*in6 + 2048) >> 12) + in1
	t0 := iclip(t0a+t4a, mn, mx)
	t1 := iclip(t1a+t5a, mn, mx)
	t2 := iclip(t2a+t6a, mn, mx)
	t3 := iclip(t3a+t7a, mn, mx)
	t4 := iclip(t0a-t4a, mn, mx)
	t5 := iclip(t1a-t5a, mn, mx)
	t6 := iclip(t2a-t6a, mn, mx)
	t7 := iclip(t3a-t7a, mn, mx)
	t4a = (((3784-4096)*t4 + 1567*t5 + 2048) >> 12) + t4
	t5a = ((1567*t4 - (3784-4096)*t5 + 2048) >> 12) - t5
	t6a = (((3784-4096)*t7 - 1567*t6 + 2048) >> 12) + t7
	t7a = ((1567*t7 + (3784-4096)*t6 + 2048) >> 12) + t6
	out[outOff+0*outS] = iclip(t0+t2, mn, mx)
	out[outOff+7*outS] = -iclip(t1+t3, mn, mx)
	t2 = iclip(t0-t2, mn, mx)
	t3 = iclip(t1-t3, mn, mx)
	out[outOff+1*outS] = -iclip(t4a+t6a, mn, mx)
	out[outOff+6*outS] = iclip(t5a+t7a, mn, mx)
	t6 = iclip(t4a-t6a, mn, mx)
	t7 = iclip(t5a-t7a, mn, mx)
	out[outOff+3*outS] = -(((t2+t3)*181 + 128) >> 8)
	out[outOff+4*outS] = ((t2-t3)*181 + 128) >> 8
	out[outOff+2*outS] = ((t6+t7)*181 + 128) >> 8
	out[outOff+5*outS] = -(((t6-t7)*181 + 128) >> 8)
}

func invAdst16Internal(in []int32, inS int, mn, mx int32, out []int32, outOff, outS int) {
	in0, in1 := in[0*inS], in[1*inS]
	in2, in3 := in[2*inS], in[3*inS]
	in4, in5 := in[4*inS], in[5*inS]
	in6, in7 := in[6*inS], in[7*inS]
	in8, in9 := in[8*inS], in[9*inS]
	in10, in11 := in[10*inS], in[11*inS]
	in12, in13 := in[12*inS], in[13*inS]
	in14, in15 := in[14*inS], in[15*inS]
	t0 := ((in15*(4091-4096) + in0*201 + 2048) >> 12) + in15
	t1 := ((in15*201 - in0*(4091-4096) + 2048) >> 12) - in0
	t2 := ((in13*(3973-4096) + in2*995 + 2048) >> 12) + in13
	t3 := ((in13*995 - in2*(3973-4096) + 2048) >> 12) - in2
	t4 := ((in11*(3703-4096) + in4*1751 + 2048) >> 12) + in11
	t5 := ((in11*1751 - in4*(3703-4096) + 2048) >> 12) - in4
	t6 := (in9*1645 + in6*1220 + 1024) >> 11
	t7 := (in9*1220 - in6*1645 + 1024) >> 11
	t8 := ((in7*2751 + in8*(3035-4096) + 2048) >> 12) + in8
	t9 := ((in7*(3035-4096) - in8*2751 + 2048) >> 12) + in7
	t10 := ((in5*2106 + in10*(3513-4096) + 2048) >> 12) + in10
	t11 := ((in5*(3513-4096) - in10*2106 + 2048) >> 12) + in5
	t12 := ((in3*1380 + in12*(3857-4096) + 2048) >> 12) + in12
	t13 := ((in3*(3857-4096) - in12*1380 + 2048) >> 12) + in3
	t14 := ((in1*601 + in14*(4052-4096) + 2048) >> 12) + in14
	t15 := ((in1*(4052-4096) - in14*601 + 2048) >> 12) + in1
	t0a := iclip(t0+t8, mn, mx)
	t1a := iclip(t1+t9, mn, mx)
	t2a := iclip(t2+t10, mn, mx)
	t3a := iclip(t3+t11, mn, mx)
	t4a := iclip(t4+t12, mn, mx)
	t5a := iclip(t5+t13, mn, mx)
	t6a := iclip(t6+t14, mn, mx)
	t7a := iclip(t7+t15, mn, mx)
	t8a := iclip(t0-t8, mn, mx)
	t9a := iclip(t1-t9, mn, mx)
	t10a := iclip(t2-t10, mn, mx)
	t11a := iclip(t3-t11, mn, mx)
	t12a := iclip(t4-t12, mn, mx)
	t13a := iclip(t5-t13, mn, mx)
	t14a := iclip(t6-t14, mn, mx)
	t15a := iclip(t7-t15, mn, mx)
	t8 = ((t8a*(4017-4096) + t9a*799 + 2048) >> 12) + t8a
	t9 = ((t8a*799 - t9a*(4017-4096) + 2048) >> 12) - t9a
	t10 = ((t10a*2276 + t11a*(3406-4096) + 2048) >> 12) + t11a
	t11 = ((t10a*(3406-4096) - t11a*2276 + 2048) >> 12) + t10a
	t12 = ((t13a*(4017-4096) - t12a*799 + 2048) >> 12) + t13a
	t13 = ((t13a*799 + t12a*(4017-4096) + 2048) >> 12) + t12a
	t14 = ((t15a*2276 - t14a*(3406-4096) + 2048) >> 12) - t14a
	t15 = ((t15a*(3406-4096) + t14a*2276 + 2048) >> 12) + t15a
	t0 = iclip(t0a+t4a, mn, mx)
	t1 = iclip(t1a+t5a, mn, mx)
	t2 = iclip(t2a+t6a, mn, mx)
	t3 = iclip(t3a+t7a, mn, mx)
	t4 = iclip(t0a-t4a, mn, mx)
	t5 = iclip(t1a-t5a, mn, mx)
	t6 = iclip(t2a-t6a, mn, mx)
	t7 = iclip(t3a-t7a, mn, mx)
	t8a = iclip(t8+t12, mn, mx)
	t9a = iclip(t9+t13, mn, mx)
	t10a = iclip(t10+t14, mn, mx)
	t11a = iclip(t11+t15, mn, mx)
	t12a = iclip(t8-t12, mn, mx)
	t13a = iclip(t9-t13, mn, mx)
	t14a = iclip(t10-t14, mn, mx)
	t15a = iclip(t11-t15, mn, mx)
	t4a = ((t4*(3784-4096) + t5*1567 + 2048) >> 12) + t4
	t5a = ((t4*1567 - t5*(3784-4096) + 2048) >> 12) - t5
	t6a = ((t7*(3784-4096) - t6*1567 + 2048) >> 12) + t7
	t7a = ((t7*1567 + t6*(3784-4096) + 2048) >> 12) + t6
	t12 = ((t12a*(3784-4096) + t13a*1567 + 2048) >> 12) + t12a
	t13 = ((t12a*1567 - t13a*(3784-4096) + 2048) >> 12) - t13a
	t14 = ((t15a*(3784-4096) - t14a*1567 + 2048) >> 12) + t15a
	t15 = ((t15a*1567 + t14a*(3784-4096) + 2048) >> 12) + t14a
	out[outOff+0*outS] = iclip(t0+t2, mn, mx)
	out[outOff+15*outS] = -iclip(t1+t3, mn, mx)
	t2a = iclip(t0-t2, mn, mx)
	t3a = iclip(t1-t3, mn, mx)
	out[outOff+3*outS] = -iclip(t4a+t6a, mn, mx)
	out[outOff+12*outS] = iclip(t5a+t7a, mn, mx)
	t6 = iclip(t4a-t6a, mn, mx)
	t7 = iclip(t5a-t7a, mn, mx)
	out[outOff+1*outS] = -iclip(t8a+t10a, mn, mx)
	out[outOff+14*outS] = iclip(t9a+t11a, mn, mx)
	t10 = iclip(t8a-t10a, mn, mx)
	t11 = iclip(t9a-t11a, mn, mx)
	out[outOff+2*outS] = iclip(t12+t14, mn, mx)
	out[outOff+13*outS] = -iclip(t13+t15, mn, mx)
	t14a = iclip(t12-t14, mn, mx)
	t15a = iclip(t13-t15, mn, mx)
	out[outOff+7*outS] = -(((t2a+t3a)*181 + 128) >> 8)
	out[outOff+8*outS] = ((t2a-t3a)*181 + 128) >> 8
	out[outOff+4*outS] = ((t6+t7)*181 + 128) >> 8
	out[outOff+11*outS] = -(((t6-t7)*181 + 128) >> 8)
	out[outOff+6*outS] = ((t10+t11)*181 + 128) >> 8
	out[outOff+9*outS] = -(((t10-t11)*181 + 128) >> 8)
	out[outOff+5*outS] = -(((t14a+t15a)*181 + 128) >> 8)
	out[outOff+10*outS] = ((t14a-t15a)*181 + 128) >> 8
}

func invAdst4(c []int32, stride int) {
	invAdst4Internal(c, stride, c, 0, stride)
}

func invFlipadst4(c []int32, stride int) {
	invAdst4Internal(c, stride, c, 3*stride, -stride)
}

func invAdst8(c []int32, stride int, mn, mx int32) {
	invAdst8Internal(c, stride, mn, mx, c, 0, stride)
}

func invFlipadst8(c []int32, stride int, mn, mx int32) {
	invAdst8Internal(c, stride, mn, mx, c, 7*stride, -stride)
}

func invAdst16(c []int32, stride int, mn, mx int32) {
	invAdst16Internal(c, stride, mn, mx, c, 0, stride)
}

func invFlipadst16(c []int32, stride int, mn, mx int32) {
	invAdst16Internal(c, stride, mn, mx, c, 15*stride, -stride)
}

func invIdentity4(c []int32, stride int) {
	for i := range 4 {
		in := c[stride*i]
		c[stride*i] = in + ((in*1697 + 2048) >> 12)
	}
}

func invIdentity8(c []int32, stride int) {
	for i := range 8 {
		c[stride*i] *= 2
	}
}

func invIdentity16(c []int32, stride int) {
	for i := range 16 {
		in := c[stride*i]
		c[stride*i] = 2*in + ((in*1697 + 1024) >> 11)
	}
}

func invIdentity32(c []int32, stride int) {
	for i := range 32 {
		c[stride*i] *= 4
	}
}

func invWht4(c []int32, stride int) {
	in0, in1 := c[0*stride], c[1*stride]
	in2, in3 := c[2*stride], c[3*stride]

	t0 := in0 + in1
	t2 := in2 - in3
	t4 := (t0 - t2) >> 1
	t3 := t4 - in3
	t1 := t4 - in1

	c[0*stride] = t0 - t3
	c[1*stride] = t3
	c[2*stride] = t1
	c[3*stride] = t2 + t1
}
