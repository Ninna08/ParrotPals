from PIL import Image, ImageDraw
import numpy as np
from scipy import ndimage
def segment():
    im=Image.open('/mnt/user-data/uploads/Cockatiel_Animation_Sprite_Sheet.png').convert('RGBA')
    a=np.array(im)
    lab,n=ndimage.label(a[:,:,3]>64,structure=np.ones((3,3)))
    sl=ndimage.find_objects(lab)
    # split sprites that touch vertically: cut at the thinnest line
    changed=True
    while changed:
        changed=False
        for i,s in enumerate(ndimage.find_objects(lab)):
            if s is None: continue
            h=s[0].stop-s[0].start
            if h>90:
                m=lab[s]==i+1
                prof=m.sum(1)
                lo,hi=int(h*.3),int(h*.7)
                cut=lo+int(np.argmin(prof[lo:hi]))
                sub=m.copy(); sub[:cut]=False
                lab[s][sub]=lab.max()+1
                changed=True
                break
    sl=ndimage.find_objects(lab)
    blobs=[]
    for i,s in enumerate(sl):
        if s is None: continue
        sz=(lab[s]==i+1).sum()
        blobs.append((i+1,sz,s))
    big=[b for b in blobs if b[1]>800]
    cy=lambda b:(b[2][0].start+b[2][0].stop)/2
    big.sort(key=cy)
    rows=[[big[0]]]
    for b in big[1:]:
        if cy(b)-np.mean([cy(x) for x in rows[-1]])>35: rows.append([])
        rows[-1].append(b)
    for r in rows: r.sort(key=lambda b:b[2][1].start)
    return im,a,lab,rows,blobs
