package com.example.parcels;

import java.util.List;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.web.bind.annotation.*;

@RestController
@RequestMapping("/api/parcels")
public class ParcelController {
    private final ParcelRepository parcels;
    private final CourierRepository couriers;

    public ParcelController(ParcelRepository parcels, CourierRepository couriers) {
        this.parcels = parcels;
        this.couriers = couriers;
    }

    @GetMapping
    @PreAuthorize("isAuthenticated()")
    public List<Parcel> all() {
        return parcels.findAll();
    }

    @GetMapping("/{code}")
    public Parcel track(@PathVariable String code) {
        return parcels.findByCode(code);
    }

    @PostMapping
    @PreAuthorize("hasRole('SHOP')")
    public Parcel send(@RequestBody Parcel parcel) {
        return parcels.save(parcel);
    }

    @DeleteMapping("/{id}")
    public void cancel(@PathVariable Long id) {
        parcels.deleteById(id);
    }

    @GetMapping("/couriers")
    @PreAuthorize("hasRole('ADMIN')")
    public List<Courier> couriers() {
        return couriers.findAll();
    }
}
